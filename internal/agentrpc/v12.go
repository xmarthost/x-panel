// SPDX-License-Identifier: Apache-2.0

package agentrpc

// v1.2: the administrator signs in as root with the server's root password.
const (
	MRootVerify   = "root.verify"   // server: is this the root password of the system?
	MRootPassword = "root.password" // server: change the root password of the system
)

type RootVerifyParams struct {
	Password string `json:"password"`
}

type RootVerifyResult struct {
	OK bool `json:"ok"`
}

type RootPasswordParams struct {
	Password string `json:"password"`
}
