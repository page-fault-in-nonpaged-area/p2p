package lab

import (
	"maps"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

type Settings map[string]any

func (s Settings) with(others Settings) Settings {
	joined := maps.Clone(s)
	for name, value := range others {
		if value == nil {
			delete(joined, name)
			continue
		}
		joined[name] = value
	}
	return joined
}

func (p *Program) common() Settings {
	pair := p.lab.Authority.issueToday(p.Name, p.host())
	return Settings{
		"environment": Environment, "certificate_file": pair.Certificate, "certificate_key_file": pair.Key,
		"listen": strings.TrimPrefix(p.URL, "https://"), "local_listen": strings.TrimPrefix(p.Local, "http://"),
		"data_folder": p.DataFolder(), "log_level": "debug",
	}
}

func (p *Program) Configure(others Settings) {
	p.settings = p.settings.with(others)
	p.lab.writeSettings(p.Name+".yml", p.settings)
}

func (l *Lab) writeSettings(name string, settings Settings) string {
	content, err := yaml.Marshal(map[string]any(settings))
	l.must(err)
	return l.Write(name, string(content))
}

func each(pause time.Duration, operations ...string) map[string]time.Duration {
	schedule := map[string]time.Duration{}
	for _, operation := range operations {
		schedule[operation] = pause
	}
	return schedule
}
