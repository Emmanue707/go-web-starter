package web

import (
	"strconv"

	"github.com/Emmanue707/go-web-starter/internal/clock"
)

func clockYear() string {
	return strconv.Itoa(clock.Now().Year())
}
