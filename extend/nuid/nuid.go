package cnuid

import "github.com/nats-io/nuid"

func Next() string {
	return nuid.Next()
}
