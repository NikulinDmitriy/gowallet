package model

import "github.com/google/uuid"

type Key struct {
	UserID    string
	Operation string
	Value     uuid.UUID
}

type Reservation struct {
	ID       string
	Response *Response
}
