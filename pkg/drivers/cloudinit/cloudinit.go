package cloudinit

import (
	"gopkg.in/yaml.v3"
)

// Config represents a subset of Cloud-Init configuration.
type Config struct {
	Users    []User   `yaml:"users,omitempty"`
	Packages []string `yaml:"packages,omitempty"`
	RunCmd   []string `yaml:"runcmd,omitempty"`
}

type User struct {
	Name              string   `yaml:"name"`
	Sudo              string   `yaml:"sudo,omitempty"`
	Groups            string   `yaml:"groups,omitempty"`
	Shell             string   `yaml:"shell,omitempty"`
	SSHAuthorizedKeys []string `yaml:"ssh_authorized_keys,omitempty"`
}

// GenerateUserData creates a Cloud-Init user-data string.
func GenerateUserData(sshKey string, extraUsers []User) (string, error) {
	config := Config{}

	// Default user (usually 'ubuntu' or 'root' depending on image, but we can enforce one)
	// If we want to ensure root access:
	if sshKey != "" {
		config.Users = append(config.Users, User{
			Name:              "root",
			SSHAuthorizedKeys: []string{sshKey},
		})
	}

	config.Users = append(config.Users, extraUsers...)

	// Marshall to YAML
	data, err := yaml.Marshal(&config)
	if err != nil {
		return "", err
	}

	return "#cloud-config\n" + string(data), nil
}
