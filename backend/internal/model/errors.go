package model

import "errors"

var ErrNotFound = errors.New("not found")
var ErrInvalidCursor = errors.New("invalid cursor")
var ErrEmailTaken = errors.New("email already taken")
var ErrInvalidCredentials = errors.New("invalid credentials")
