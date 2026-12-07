/*
Copyright 2026 BlanketOps.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

//go:build ignore

package grpc_test

// Values the tests in this package repeat.
const (
	testCommitSHA = "abc1234"
	mainBranch    = "main"
	apiUnit       = "for-kaniko-app-api"
	workerUnit    = "for-kaniko-app-worker"
	gitSSHSecret  = "git-ssh-credentials"
)
