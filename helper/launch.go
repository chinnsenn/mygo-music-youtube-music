package browsersession

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

const SignInURL = "https://music.youtube.com/"

type LaunchCommand struct {
	Executable string
	Args       []string
}

// PlanLaunch 不把启动能力缺失退回默认浏览器。
func PlanLaunch(profile Profile) (LaunchCommand, error) {
	unavailable := errors.New("selected browser profile launch is unavailable")
	if !profile.CanLaunchSelectedProfile || !filepath.IsAbs(profile.Executable) || !regularFile(profile.Executable) || !filepath.IsAbs(profile.ProfileDir) || !regularFile(profile.StorePath) {
		return LaunchCommand{}, unavailable
	}
	if !within(profile.ProfileDir, profile.StorePath) {
		return LaunchCommand{}, unavailable
	}
	var args []string
	switch profile.Browser {
	case "chrome", "chromium", "edge", "brave", "vivaldi":
		if !within(profile.UserDataDir, profile.ProfileDir) || filepath.Dir(profile.ProfileDir) != profile.UserDataDir {
			return LaunchCommand{}, unavailable
		}
		args = []string{"--user-data-dir=" + profile.UserDataDir, "--profile-directory=" + filepath.Base(profile.ProfileDir), SignInURL}
	case "firefox":
		args = []string{"--profile", profile.ProfileDir, SignInURL}
	default:
		return LaunchCommand{}, unavailable
	}
	return LaunchCommand{Executable: profile.Executable, Args: args}, nil
}

// LaunchProfile 启动用户浏览器，不继承协议管道、不随 helper 取消而杀浏览器。
func LaunchProfile(profile Profile) error {
	plan, err := PlanLaunch(profile)
	if err != nil {
		return err
	}
	command := exec.Command(plan.Executable, plan.Args...)
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return errors.New("browser output could not be isolated")
	}
	defer null.Close()
	command.Stdin = null
	command.Stdout = null
	command.Stderr = null
	if err := command.Start(); err != nil {
		return errors.New("selected browser could not be started")
	}
	go func() { _ = command.Wait() }()
	return nil
}
