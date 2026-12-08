package workbench

import (
	"errors"
	"path/filepath"
)

// A single-user workspace retains the existing encrypted settings/vault store.
// Its wrapping credential is managed in private files owned by the OS user;
// there is no application username/password or registration step.
func loadSingleUserWorkspace(profile string) (*localAccount, error) {
	a, err := loadLocalAccount(profile)
	if err != nil {
		return nil, err
	}
	if a.record != nil && !a.record.SingleUserWorkspace {
		return nil, errors.New("此配置目录包含旧的密码保护工作区。已有数据未修改；请为免登录版选择新的独立配置目录（CAGE_AGENTS_CONFIG）。")
	}
	a.noLogin = true
	action := "resume"
	if a.record == nil {
		action = "create"
	}
	if err := a.trustedLogin(action, "", filepath.Join(profile, "workspace-credentials")); err != nil {
		return nil, err
	}
	// Access still requires the private launcher/SSH session cookie and origin
	// checks. The additional Cage password gate is intentionally absent.
	a.mu.Lock()
	a.trustedSession = false
	a.mu.Unlock()
	return a, nil
}
