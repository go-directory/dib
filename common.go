package dib

import (
	"github.com/go-directory/common"
)

type counter = common.Counter

type commonErr = common.Error

func backendError(msg ...string) (err commonErr) {
	err = common.ErrorBackend.New(msg...)
	err.SetHeader("backend:")
	return
}

func configError(msg ...string) (err commonErr) {
	err = common.ErrorConfig.New(msg...)
	err.SetHeader("config:")
	return
}
