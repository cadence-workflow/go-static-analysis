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

package rules

import "github.com/cadence-workflow/go-static-analysis/internal/ruleset"

// AntipatternRegistry returns a new registry holding the Bucket 1 rules in a
// fixed, deterministic order.
func AntipatternRegistry() *ruleset.Registry {
	reg := &ruleset.Registry{}
	reg.Add(ForbiddenCallRule{})
	reg.Add(ForbiddenVarRule{})
	reg.Add(ConcurrencyRule{})
	reg.Add(MapRangeRule{})
	return reg
}
