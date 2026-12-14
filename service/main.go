// SILVER - Service Wrapper
//
// Copyright (c) 2014-2025 PaperCut Software http://www.papercut.com/
// Use of this source code is governed by an MIT or GPL Version 2 license.
// See the project's LICENSE file for more information.
package main

import (
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kardianos/service"
	"github.com/papercutsoftware/silver/lib/crashlog"
	"github.com/papercutsoftware/silver/lib/logging"
	"github.com/papercutsoftware/silver/lib/osutils"
	"github.com/papercutsoftware/silver/lib/pathutils"
	"github.com/papercutsoftware/silver/service/cmdutil"
	"github.com/papercutsoftware/silver/service/config"
	"github.com/papercutsoftware/silver/service/reloadfile"
	"github.com/papercutsoftware/silver/service/svcutil"
	"github.com/robfig/cron"
)

const (
	defaultRefreshPoll = 10 * time.Second
)

type context struct {
	conf         *config.Config
	terminate    chan struct{}
	logger       *log.Logger
	errorLogger  *log.Logger
	runningGroup sync.WaitGroup
	cronManager  *cron.Cron
}

func main() {
	os.Exit(run())
}

// Version represents the build version string, set at build time via -ldflags "-X main.Version=x.y.z".
var Version = "dev"

func printVersion() {
	fmt.Printf("silver version %s %s/%s\n", Version, runtime.GOOS, runtime.GOARCH)
}

func run() (exitCode int) {
	// Parse CLI args early to support diagnostic version command without requiring a config file.
	action, actionArgs, parseErr := parse(os.Args)
	if parseErr == nil && action == "version" {
		printVersion()
		return 0
	}

	err := os.Chdir(exeFolder())
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ERROR: Unable to set working directory: %v\n", err)
		return 1
	}

	ctx := &context{}

	// Parse config (we don't action any errors quite yet)
	var skipped []error
	ctx.conf, skipped, err = loadConf(action)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ERROR: Invalid config - %v\n", err)
		return 1
	}
	if !isServiceRun(os.Args) {
		reportSkippedIncludes(func(format string, v ...interface{}) {
			_, _ = fmt.Fprintf(os.Stderr, format+"\n", v...)
		}, skipped)
	}
	if parseErr != nil {
		printUsage(ctx.conf.ServiceDescription.DisplayName, ctx.conf.ServiceDescription.Description)
		return 1
	}

	setupEnvironment(ctx.conf)

	switch action {
	case "command":
		return execCommand(ctx, actionArgs)
	case "validate":
		fmt.Println("Config is valid")
		return 0
	case "install":
		if err = writeProxyConf(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "WARNING: Unable to store HTTP Proxy settings: %v\n", err)
		}
		defer func() {
			if exitCode != 0 {
				return
			}
			restartConfig := svcutil.RestartConfig{
				ServiceName:         serviceName(),
				RestartDelay:        10 * time.Second,
				ResetFailCountAfter: 0,
			}
			if err = svcutil.SetServiceToRestart(restartConfig); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "WARNING: Failed to set auto restart on failure: %v\n", err)
			}
		}()
		fallthrough
	default:
		return osServiceControl(ctx, skipped)
	}
}

func osServiceControl(ctx *context, skippedIncludes []error) int {
	serviceName := serviceName()

	// Setup service
	level := service.ServiceLevel(ctx.conf.ServiceConfig.ServiceLevel)
	svcConfig := &service.Config{
		Name:         serviceName,
		DisplayName:  ctx.conf.ServiceDescription.DisplayName,
		Description:  ctx.conf.ServiceDescription.Description,
		UserName:     ctx.conf.ServiceConfig.UserName,
		ServiceLevel: level,
		// Linux backends still read the legacy UserService option.
		Option: service.KeyValue{"UserService": level == service.ServiceLevelUser},
	}

	osService := &osService{ctx: ctx}
	svc, err := service.New(osService, svcConfig)
	if err != nil {
		fmt.Printf("ERROR: Invalid service config: %v\n", err)
		return 1
	}

	if !isServiceRun(os.Args) {
		err = service.Control(svc, controlAction(os.Args[1]))
		if err != nil {
			fmt.Printf("ERROR: Invalid service command: %v\n", err)
			return 1
		}
		return 0
	}

	// Only the running service sets up its log. Control commands (e.g. install) may
	// run elevated and must not create log dirs/files under that account.
	consoleMode := setupLogger(ctx, serviceName)
	reportSkippedIncludes(ctx.logger.Printf, skippedIncludes)

	startCrashLog(crashlog.Options{
		Path:    ctx.conf.ServiceConfig.CrashLogFile,
		Owner:   ctx.conf.ServiceConfig.UserName,
		Version: Version,
	}, consoleMode, ctx.logger)
	err = svc.Run()
	if err != nil {
		ctx.errorLogger.Printf("ERROR: %v", err)
		fmt.Printf("ERROR: %v\n", err)
		return 1
	}

	pidFile := ctx.conf.ServiceConfig.PidFile
	if pidFile != "" {
		_ = os.WriteFile(pidFile, []byte(fmt.Sprintf("%d\n", os.Getpid())), 0644)
	}
	return 0
}

func setupLogger(ctx *context, serviceName string) (consoleMode bool) {
	logFile := ctx.conf.ServiceConfig.LogFile
	maxSize := int64(ctx.conf.ServiceConfig.LogFileMaxSizeMb) * 1024 * 1024
	if logFile == "" {
		logFile = serviceName + ".log"
	}
	// Log dirs a user-level service creates (e.g. under ${UserData}) must be user-only.
	logDirPerm := os.FileMode(0o755)
	switch service.ServiceLevel(ctx.conf.ServiceConfig.ServiceLevel) {
	case service.ServiceLevelUser, service.ServiceLevelAllUsers:
		logDirPerm = 0o700
	}
	// Console mode writes info logs to stdout and error logs to stderr.
	consoleMode = logFile == "os.stdout"
	if consoleMode {
		ctx.logger = logging.NewConsoleLogger(ctx.conf.ServiceConfig.LogFileTimestampFormat)
		ctx.errorLogger = logging.NewConsoleErrorLogger(ctx.conf.ServiceConfig.LogFileTimestampFormat)
	} else {
		ctx.logger = logging.NewFileLoggerWithDirPerm(logFile, ctx.conf.ServiceConfig.UserName, maxSize, ctx.conf.ServiceConfig.LogFileMaxBackupFiles, ctx.conf.ServiceConfig.LogFileTimestampFormat, logDirPerm)
		ctx.errorLogger = ctx.logger // use the same output for both stdout and errors
	}

	return consoleMode
}

// startCrashLog enables crash logging unless Silver is in console mode. Crash
// logging takes over stderr, where the console error logger writes, so the two
// can't be used together.
func startCrashLog(opts crashlog.Options, consoleMode bool, logger *log.Logger) {
	if consoleMode {
		if opts.Path != "" {
			logger.Printf(`WARNING: CrashLogFile is ignored because LogFile is "os.stdout". The two settings can't be used together.`)
		}
		return
	}
	crashlog.Start(opts, logger)
}

func printUsage(svcDisplayName, svcDesc string) {
	fmt.Printf("%s (%s)\n", svcDisplayName,
		serviceName())
	fmt.Printf("%s\n\n", svcDesc)
	fmt.Printf("Usage:\n")
	fmt.Printf("%s [install|uninstall|start|stop|startallusers|stopallusers|command|validate|run|version|help] [command-name]\n", exeName())
	fmt.Printf("  install       - Install the service.\n")
	fmt.Printf("  uninstall     - Remove/uninstall the service.\n")
	fmt.Printf("  start         - Start an installed service.\n")
	fmt.Printf("  stop          - Stop an installed service.\n")
	fmt.Printf("  startallusers - Start the service for every logged-in user (allusers level, root).\n")
	fmt.Printf("  stopallusers  - Stop the service for every logged-in user (allusers level, root).\n")
	fmt.Printf("  validate      - Test the configuration file.\n")
	fmt.Printf("  run           - Run service on in command-line mode.\n")
	fmt.Printf("  command       - Run a command [command-name].\n")
	fmt.Printf("  version       - Display version and target OS/architecture.\n")
	fmt.Printf("  help          - This usage message.\n")
}

// controlAction maps Silver's CLI action names to the kardianos service.Control actions.
func controlAction(action string) string {
	switch action {
	case "startallusers":
		return service.AllUsersControlAction[0] // "startall"
	case "stopallusers":
		return service.AllUsersControlAction[1] // "stopall"
	}
	return action
}

func isServiceRun(args []string) bool {
	return len(args) <= 1 || args[1] == "run"
}

// loadConf loads the main config and its includes for the given CLI action
// (or "" when started by the service manager). Includes that fail to load
// are skipped and returned in skipped; err is only non-nil if the main
// config fails to load.
func loadConf(action string) (conf *config.Config, skipped []error, err error) {
	// FIXME: Not Get this function out of utils.
	confPath := getConfigFilePath()
	vars := config.ReplacementVars{
		ServiceName: serviceName(),
		ServiceRoot: exeFolder(),
		UserData:    userDataResolver(action),
	}
	return loadConfFrom(confPath, vars)
}

// loadConfFrom loads the conf at confPath and resolves Includes
func loadConfFrom(confPath string, vars config.ReplacementVars) (conf *config.Config, skipped []error, err error) {
	conf, err = config.LoadConfig(confPath, vars)
	if err != nil {
		return nil, nil, err
	}
	conf, skipped = config.MergeIncludes(*conf, conf.Include, vars)
	return conf, skipped, nil
}

func reportSkippedIncludes(printf func(format string, v ...interface{}), skipped []error) {
	for _, err := range skipped {
		printf("WARNING: %v", err)
	}
}

// userDataResolver returns how ${UserData} is resolved for action. Only running the service and
// the commands it runs use the value, and they run as the user. Control actions (install,
// uninstall, start, stop, startallusers, stopallusers, validate) run as root, SYSTEM or an
// installer account that may have no home directory or LOCALAPPDATA, so they keep the token
// unresolved, as the updater does with config.LoadConfigNoReplacements.
func userDataResolver(action string) func() (string, error) {
	switch action {
	case "", "run", "command":
		// Resolved only if the conf uses ${UserData}; load() reports any error.
		return func() (string, error) { return config.UserDataDir(serviceName()) }
	default:
		return func() (string, error) { return config.UserDataVar, nil }
	}
}

func setupEnvironment(conf *config.Config) {
	// Load Silver spacific
	_ = os.Setenv("SILVER_SERVICE_NAME", conf.ServiceDescription.Name)
	_ = os.Setenv("SILVER_SERVICE_ROOT", exeFolder())
	_ = os.Setenv("SILVER_SERVICE_PID", fmt.Sprint(os.Getpid()))

	// If we have HTTP proxy conf, load this
	if b, err := os.ReadFile(proxyConfFile()); err == nil {
		proxy := strings.TrimSpace(string(b))
		if proxy != "" {
			_ = os.Setenv("SILVER_HTTP_PROXY", proxy)
		}
	}

	// Load any configured env
	for k, v := range conf.EnvironmentVars {
		_ = os.Setenv(k, v)
	}
}

func writeProxyConf() error {
	proxy, err := osutils.GetHTTPProxy()
	if err != nil {
		proxy = ""
	}
	return os.WriteFile(proxyConfFile(), []byte(proxy+"\n"), 0644)
}

func proxyConfFile() string {
	return filepath.Join(exeFolder(), "http-proxy.conf")
}

func execCommand(ctx *context, args []string) int {
	/*
	 *  IMPORTANT:
	 *  Don't write to any log files, etc.  Commands are not system service code.
	 *  Commands should be thought of as a "symlink" style, and run under a different
	 *  user context.
	 *
	 *  args format: 1st element is the command. Any extras are appended to the command.
	 */
	if len(ctx.conf.Commands) == 0 {
		_, _ = fmt.Fprintf(os.Stderr, "There are no commands configured!\n")
		return 1
	}

	var cmd *config.Command
	if len(args) > 0 {
		cmdName := args[0]
		cmd = ctx.conf.FindCommand(cmdName)
	}

	if cmd == nil {
		// Print command usage
		_, _ = fmt.Fprintf(os.Stderr, "Valid commands are:\n")
		for _, command := range ctx.conf.Commands {
			_, _ = fmt.Fprintf(os.Stderr, "    %s\n", command.Name)
		}
		return 1
	}

	cmdConf := cmdutil.CommandConfig{}
	cmdConf.Path = pathutils.FindLastFile(cmd.Path)
	// Append any extra commands
	cmdConf.Args = append(cmd.Args, args[1:]...)
	// FIXME: Maybe unit conversion should be in the config layer?
	cmdConf.ExecTimeout = time.Second * time.Duration(cmd.TimeoutSecs)

	exitCode, err := cmdutil.Execute(cmdConf)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
	}
	return exitCode
}

type osService struct {
	ctx *context
}

func (o *osService) Start(s service.Service) error {
	msg := fmt.Sprintf("Service '%s' started.", serviceName())
	o.ctx.logger.Print(msg)
	logToSystem(s, msg)

	proxy := os.Getenv("SILVER_HTTP_PROXY")
	if proxy != "" {
		o.ctx.logger.Printf("Proxy set to: '%s'", proxy)
	}

	reloadFile := o.ctx.conf.ServiceConfig.ReloadFile
	mode := reloadModeFor(o.ctx.conf)
	reload := reloadfile.NewWatcher(reloadFile, mode)
	o.ctx.logger.Printf("Watching reload file '%s' in %s mode.", reloadFile, mode)

	doStart(o.ctx)
	go watchForReload(o.ctx, reload)

	return nil
}

func doStart(ctx *context) {
	sf := stopFileName(ctx)
	if sf != "" {
		_ = os.Remove(sf)
	}
	ctx.terminate = make(chan struct{})
	execStartupTasks(ctx)
	setupScheduledTasks(ctx)
	startServices(ctx)
}

func (o *osService) Stop(s service.Service) error {
	o.ctx.logger.Printf("Stopping '%s' service...", serviceName())

	doStop(o.ctx)

	pidFile := o.ctx.conf.ServiceConfig.PidFile
	if pidFile != "" {
		_ = os.Remove(pidFile)
	}

	msg := fmt.Sprintf("Stopped '%s' service.", serviceName())
	o.ctx.logger.Print(msg)

	logToSystem(s, msg)
	return nil
}

// logToSystem also sends msg to the OS service log (Event Log, syslog). It is
// skipped when Silver is not run by a service manager: the console logger used
// then writes to the original stderr, which is the crash log on Unix when
// CrashLogFile is set, and the message is already in Silver's log.
func logToSystem(s service.Service, msg string) {
	if service.Interactive() {
		return
	}
	sysLogger, err := s.Logger(nil)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ERROR: Creating sysLogger %v\n", err)
		return
	}
	_ = sysLogger.Info(msg)
}

func stopFileName(ctx *context) string {
	stopFile := ctx.conf.ServiceConfig.StopFile
	if stopFile != "disabled" {
		return ""
	}
	return stopFile
}

func doStop(ctx *context) {
	// Create stop file... another method to signal services to stop.
	sf := stopFileName(ctx)
	if sf != "" {
		_ = os.WriteFile(sf, nil, 0644)
		defer os.Remove(sf)
	}
	if ctx.cronManager != nil {
		ctx.cronManager.Stop()
		ctx.cronManager = nil
	}
	if ctx.terminate != nil {
		close(ctx.terminate)
	}
	ctx.runningGroup.Wait()
}

func reloadModeFor(conf *config.Config) reloadfile.Mode {
	if isAllUsersService(conf) {
		return reloadfile.Observe
	}
	return reloadfile.Consume
}

func isAllUsersService(conf *config.Config) bool {
	return service.ServiceLevel(conf.ServiceConfig.ServiceLevel) == service.ServiceLevelAllUsers
}

func watchForReload(ctx *context, reload reloadfile.Watcher) {
	for {
		// FIXME: File system notification rather than polling?
		time.Sleep(defaultRefreshPoll)
		if reload.Poll() {
			ctx.logger.Printf("Reload requested. Services will now restart.")
			doStop(ctx)
			time.Sleep(time.Second)
			reloadConf(ctx, func() (*config.Config, []error, error) { return loadConf("run") })
			doStart(ctx)
		}
	}
}

// reloadConf replaces ctx.conf using load and logs any skipped includes as warnings. If load
// fails, it logs the error and leaves ctx.conf unchanged.
func reloadConf(ctx *context, load func() (*config.Config, []error, error)) {
	conf, skipped, err := load()
	if err != nil {
		ctx.errorLogger.Printf("ERROR: Reload failed, keeping the previous config: %v", err)
		return
	}
	reportSkippedIncludes(ctx.logger.Printf, skipped)
	ctx.conf = conf
}

func execStartupTasks(ctx *context) {
	ctx.logger.Printf("Starting %d startup tasks.", len(ctx.conf.StartupTasks))
	for _, task := range ctx.conf.StartupTasks {
		runTask := func(task config.StartupTask) {
			ctx.runningGroup.Add(1)
			defer ctx.runningGroup.Done()
			taskName := path.Base(task.Path)
			taskConfig := createTaskConfig(ctx, task.Task)
			if exitCode, err := svcutil.ExecuteTask(ctx.terminate, taskConfig); err != nil {
				ctx.errorLogger.Printf("ERROR: Startup task '%s' reported: %v", taskName, err)
			} else {
				ctx.logger.Printf("Startup task '%s' finished with exit code %d", taskName, exitCode)
			}
		}
		if task.Async {
			go runTask(task)
		} else {
			if task.StartupDelaySecs > 0 || task.StartupRandomDelaySecs > 0 {
				ctx.logger.Printf("WARNING: Only Async startup tasks should have startup delays.")
			}
			runTask(task)
		}
	}
}

func startServices(ctx *context) {
	ctx.logger.Printf("Starting %d services.", len(ctx.conf.Services))

	ctx.runningGroup.Add(len(ctx.conf.Services))
	for _, srv := range ctx.conf.Services {
		go func(service config.Service) {
			defer ctx.runningGroup.Done()

			serviceName := path.Base(service.Path)
			svcConfig := svcutil.ServiceConfig{}
			svcConfig.Path = pathutils.FindLastFile(service.Path)
			svcConfig.Args = service.Args
			svcConfig.GracefulShutDown = time.Duration(service.GracefulShutdownTimeoutSecs) * time.Second
			svcConfig.StartupDelay = time.Duration(service.StartupDelaySecs) * time.Second
			svcConfig.Logger = ctx.logger
			svcConfig.ErrorLogger = ctx.errorLogger
			svcConfig.CrashConfig = svcutil.CrashConfig{
				MaxCountPerHour: service.MaxCrashCountPerHour,
				RestartDelay:    time.Duration(service.RestartDelaySecs) * time.Second,
			}
			if service.MonitorPing != nil {
				svcConfig.MonitorConfig = svcutil.MonitorConfig{
					URL:                   service.MonitorPing.URL,
					StartupDelay:          time.Duration(service.MonitorPing.StartupDelaySecs) * time.Second,
					Interval:              time.Duration(service.MonitorPing.IntervalSecs) * time.Second,
					Timeout:               time.Duration(service.MonitorPing.TimeoutSecs) * time.Second,
					RestartOnFailureCount: service.MonitorPing.RestartOnFailureCount,
				}
			}
			if err := svcutil.ExecuteService(ctx.terminate, svcConfig); err != nil {
				ctx.errorLogger.Printf("ERROR: Service '%s' reported: %v", serviceName, err)
			}
		}(srv)
	}
}

func createTaskConfig(ctx *context, task config.Task) svcutil.TaskConfig {
	taskConfig := svcutil.TaskConfig{}
	taskConfig.Path = pathutils.FindLastFile(task.Path)
	taskConfig.Args = task.Args
	taskConfig.ExecTimeout = time.Duration(task.TimeoutSecs) * time.Second
	taskConfig.StartupDelay = time.Duration(task.StartupDelaySecs) * time.Second
	taskConfig.StartupRandomDelay = time.Duration(task.StartupRandomDelaySecs) * time.Second
	taskConfig.Logger = ctx.logger
	taskConfig.ErrorLogger = ctx.errorLogger
	return taskConfig
}

func setupScheduledTasks(ctx *context) {
	ctx.logger.Printf("Setting up %d scheduled tasks.", len(ctx.conf.ScheduledTasks))
	ctx.cronManager = cron.New()
	for _, scheduledTask := range ctx.conf.ScheduledTasks {
		taskConfig := createTaskConfig(ctx, scheduledTask.Task)
		runTask := func() {
			ctx.runningGroup.Add(1)
			defer ctx.runningGroup.Done()
			taskName := path.Base(taskConfig.Path)
			ctx.logger.Printf("Running schedule task '%s'", taskName)
			if exitCode, err := svcutil.ExecuteTask(ctx.terminate, taskConfig); err != nil {
				ctx.errorLogger.Printf("ERROR: Scheduled task '%s' reported: %v", taskName, err)
			} else {
				ctx.logger.Printf("The task '%s' finished with exit code %d", taskName, exitCode)
			}
		}
		err := ctx.cronManager.AddFunc(scheduledTask.Schedule, runTask)
		if err != nil {
			ctx.errorLogger.Printf("ERROR: Unable to schedule task '%s': %v", scheduledTask.Path, err)
		}
	}
	ctx.cronManager.Start()
}
