package graph

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"time"
)

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func randomFileSize() int {
	n, _ := rand.Int(rand.Reader, big.NewInt(1048576-1024))
	return int(n.Int64()) + 1024
}

func randomBytes(size int) []byte {
	b := make([]byte, size)
	rand.Read(b)
	return b
}

func randomSubject() string {
	return fmt.Sprintf("M365 KeepAlive - %s", time.Now().UTC().Format(time.RFC3339))
}

func randomBody() string {
	return fmt.Sprintf("Automated keepalive message generated at %s. Ref: %s",
		time.Now().UTC().Format(time.RFC3339), randomHex(8))
}
