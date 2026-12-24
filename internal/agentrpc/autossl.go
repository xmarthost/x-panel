// SPDX-License-Identifier: Apache-2.0

package agentrpc

// MACMEAccount reads or renews the server's registration at the certificate authority.
const MACMEAccount = "acme.account" // ACMEAccountReq -> ACMEAccount

// MACMEProbe makes the file every site answers with, so that the panel can see
// whether a name leads to this very server.
const MACMEProbe = "acme.probe" // Empty -> ACMEProbe

// ACMEProbePath is where it is served.
const ACMEProbePath = "/.well-known/acme-challenge/xpanel-probe"

type ACMEProbe struct {
	Token string `json:"token"`
}

type ACMEAccountReq struct {
	Email string `json:"email"`
	Renew bool   `json:"renew"` // register again with a new key
}

type ACMEAccount struct {
	URI   string `json:"uri"`   // "" = not registered yet
	Terms string `json:"terms"` // address of the terms of service, "" = the authority does not answer
}
