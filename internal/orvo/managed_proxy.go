package orvo

import "github.com/wuyongheng2001-lab/Orvo/internal/managedproxy"

func (c Config) RequireManagedProxy(profile string) error {
	_, err := managedproxy.Applied(profile, c.ProxyURL, c.ProxyRevision)
	return err
}
