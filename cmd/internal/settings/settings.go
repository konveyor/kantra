package settings

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/codingconcepts/env"
	"github.com/konveyor-ecosystem/kantra/pkg/util"
)

// Build-time variables set via ldflags.
//
// Example:
//
//	--ldflags="-X 'github.com/konveyor-ecosystem/kantra/cmd/internal/settings.Version=1.2.3' \
//	           -X 'github.com/konveyor-ecosystem/kantra/cmd/internal/settings.BuildCommit=$(git rev-parse HEAD)' \
//	           -X 'github.com/konveyor-ecosystem/kantra/cmd/internal/settings.ConfigDirName=mytool'"
var (
	BuildCommit = ""
	Version     = "latest"

	RootCommandName = "kantra"
	// ConfigDirName is the basename (without leading dot) of the user config directory
	// under $HOME or $XDG_CONFIG_HOME (e.g. "kantra" -> ~/.kantra). Override at build time.
	ConfigDirName       = "kantra"
	RulesetsLocation    = "rulesets"
	JavaProviderImage   = "quay.io/konveyor/java-external-provider"
	GoProviderImage     = "quay.io/konveyor/go-external-provider"
	PythonProviderImage = "quay.io/konveyor/python-external-provider"
	NodeJSProviderImage = "quay.io/konveyor/nodejs-external-provider"
	CsharpProviderImage = "quay.io/konveyor/c-sharp-provider"
	RunnerImage         = "quay.io/konveyor/kantra"
)

// Settings is the global configuration instance, loaded once at startup.
var Settings = &Config{}

// Config holds runtime configuration populated from environment variables and build-time defaults.
type Config struct {
	RootCommandName     string `env:"CMD_NAME" default:"kantra"`
	ContainerBinary     string `env:"CONTAINER_TOOL" default:"/usr/bin/podman"`
	RunnerImage         string `env:"RUNNER_IMG" default:"quay.io/konveyor/kantra"`
	JvmMaxMem           string `env:"JVM_MAX_MEM" default:""`
	JavaProviderImage   string `env:"JAVA_PROVIDER_IMG" default:"quay.io/konveyor/java-external-provider:latest"`
	GoProviderImage     string `env:"GO_PROVIDER_IMG" default:"quay.io/konveyor/go-external-provider:latest"`
	PythonProviderImage string `env:"PYTHON_PROVIDER_IMG" default:"quay.io/konveyor/python-external-provider:latest"`
	NodeJSProviderImage string `env:"NODEJS_PROVIDER_IMG" default:"quay.io/konveyor/nodejs-external-provider:latest"`
	CsharpProviderImage string `env:"CSHARP_PROVIDER_IMG" default:"quay.io/konveyor/c-sharp-provider:latest"`
}

// ConfigDirBasename returns the dot-prefixed config directory name (from ConfigDirName).
func ConfigDirBasename() string {
	name := ConfigDirName
	if name == "" {
		name = "kantra"
	}
	if strings.HasPrefix(name, ".") {
		return name
	}
	return "." + name
}

func (c *Config) Load() error {
	if err := c.loadConfigDir(); err != nil {
		return err
	}
	if err := c.loadCommandName(); err != nil {
		return err
	}
	if err := c.loadDefaultPodmanBin(); err != nil {
		return err
	}
	if err := c.loadRunnerImg(); err != nil {
		return err
	}
	if err := c.loadProviders(); err != nil {
		return err
	}
	err := env.Set(c)
	if err != nil {
		return err
	}
	return nil
}

func (c *Config) loadDefaultPodmanBin() error {
	// Respect existing CONTAINER_TOOL setting.
	if os.Getenv("CONTAINER_TOOL") != "" {
		return nil
	}
	podmanBin := os.Getenv("PODMAN_BIN")
	if podmanBin != "" {
		os.Setenv("CONTAINER_TOOL", podmanBin)
		return nil
	}
	// Try to use podman. If it's not found, try to use docker.
	found, err := c.trySetDefaultPodmanBin("podman")
	if err != nil {
		return err
	}
	if !found {
		if _, err = c.trySetDefaultPodmanBin("docker"); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) trySetDefaultPodmanBin(file string) (found bool, err error) {
	path, err := exec.LookPath(file)
	// Ignore all errors other than ErrDot.
	if err != nil && errors.Is(err, exec.ErrDot) {
		return false, err
	}
	// If file was found in PATH and it's not already going to be used, specify it in the env var.
	if path != "" && path != c.ContainerBinary {
		os.Setenv("CONTAINER_TOOL", path)
		return true, nil
	}
	return false, nil
}

func (c *Config) loadRunnerImg() error {
	// TODO(maufart): ensure Config struct works/parses it values from ENV and defaults correctly
	// Respect existing RUNNER_IMG setting
	if os.Getenv("RUNNER_IMG") != "" {
		return nil
	}
	err := os.Setenv("RUNNER_IMG", withDefaultVersionTag(RunnerImage, Version))
	if err != nil {
		return err
	}

	return nil
}

// withDefaultVersionTag returns image unchanged when it already carries a tag
// or is pinned by digest, otherwise it appends ":version".
//
// Images may be built with a tag baked into the ldflags that does not match the
// bare Version string, for example
//
//	-X '.../settings.RunnerImage=quay.io/konveyor/kantra:v1.2.3'
//	-X '.../settings.Version=1.2.3'
//
// Appending the version unconditionally turned such a reference into the
// invalid "quay.io/konveyor/kantra:v1.2.3:1.2.3".
func withDefaultVersionTag(image, version string) string {
	if image == "" || version == "" {
		return image
	}
	if strings.Contains(image, "@") {
		// Digest-pinned reference, nothing to add.
		return image
	}
	if lastSlash, lastColon := strings.LastIndex(image, "/"), strings.LastIndex(image, ":"); lastColon > lastSlash {
		// Already tagged (e.g. :latest, :1.2.3, :v1.2.3).
		return image
	}
	return fmt.Sprintf("%v:%v", image, version)
}

func (c *Config) loadConfigDir() error {
	util.SetConfigDirBasename(ConfigDirBasename())
	return nil
}

func (c *Config) loadCommandName() error {
	if RootCommandName != "kantra" {
		err := os.Setenv("CMD_NAME", RootCommandName)
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) loadProviders() error {
	// Images may already carry a tag baked in at build time; only add a
	// version tag when the reference has none.
	if os.Getenv("JAVA_PROVIDER_IMG") == "" {
		err := os.Setenv("JAVA_PROVIDER_IMG", withDefaultVersionTag(JavaProviderImage, Version))
		if err != nil {
			return err
		}
	}

	if os.Getenv("GO_PROVIDER_IMG") == "" {
		err := os.Setenv("GO_PROVIDER_IMG", withDefaultVersionTag(GoProviderImage, Version))
		if err != nil {
			return err
		}
	}

	if os.Getenv("PYTHON_PROVIDER_IMG") == "" {
		err := os.Setenv("PYTHON_PROVIDER_IMG", withDefaultVersionTag(PythonProviderImage, Version))
		if err != nil {
			return err
		}
	}

	if os.Getenv("NODEJS_PROVIDER_IMG") == "" {
		err := os.Setenv("NODEJS_PROVIDER_IMG", withDefaultVersionTag(NodeJSProviderImage, Version))
		if err != nil {
			return err
		}
	}

	if os.Getenv("CSHARP_PROVIDER_IMG") == "" {
		err := os.Setenv("CSHARP_PROVIDER_IMG", withDefaultVersionTag(CsharpProviderImage, Version))
		if err != nil {
			return err
		}
	}

	return nil
}
