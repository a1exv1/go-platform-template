package cli

import (
	"context"
	"errors"
)

var errNotImplemented = errors.New("команда ещё не реализована")

func (a *app) cmdAdd(context.Context, []string) error     { return errNotImplemented }
func (a *app) cmdUpgrade(context.Context, []string) error { return errNotImplemented }
func (a *app) cmdDetach(context.Context, []string) error  { return errNotImplemented }
func (a *app) cmdCheck(context.Context, []string) error   { return errNotImplemented }

func renderOther(context.Context, *app, string, []byte) (string, func(), error) {
	return "", nil, errNotImplemented
}
