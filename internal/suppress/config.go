// Copyright 2026 Uber Technologies, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package suppress

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the YAML-backed analyzer configuration (Phase-1 stub; extended by
// the bucket rules later). Keys use fully-qualified names as produced by
// cadenceids.QualifiedName.
type Config struct {
	// IdentOverrides forces a determinism verdict for a qualified name:
	// true = treat as non-deterministic, false = treat as deterministic.
	IdentOverrides map[string]bool `yaml:"idents"`
	// AcceptsNonDetParams lists additional functions whose arguments must not be
	// descended into (like workflow.SideEffect).
	AcceptsNonDetParams []string `yaml:"accepts_nondet_params"`
}

// LoadConfig reads YAML config from path. An empty path yields an empty config.
func LoadConfig(path string) (*Config, error) {
	if path == "" {
		return &Config{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &c, nil
}
