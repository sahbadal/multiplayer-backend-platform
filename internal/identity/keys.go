package identity

import "fmt"

const (
	KeyPrefixRegInit       = "reg_init:%s"
	KeyPrefixRegFails      = "reg_fails:%s"
	KeyPrefixWebAuthnLogin = "webauthn_login:%s"
	KeyPrefixWebAuthnReg   = "webauthn_reg:%s"
)

func keyRegInit(email string) string       { return fmt.Sprintf(KeyPrefixRegInit, email) }
func keyRegFails(email string) string      { return fmt.Sprintf(KeyPrefixRegFails, email) }
func keyWebAuthnLogin(email string) string { return fmt.Sprintf(KeyPrefixWebAuthnLogin, email) }
func keyWebAuthnReg(userID string) string  { return fmt.Sprintf(KeyPrefixWebAuthnReg, userID) }
