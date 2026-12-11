package services

import (
	"errors"
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestTicketTypesKeepOneActiveDefault(t *testing.T) {
	admin := auth.Identity{Role: auth.RoleAdministrator}
	service := &Service{}

	cases := []struct {
		name  string
		input []TicketTypeInput
		key   error
	}{
		{"empty", nil, ErrTicketTypesEmpty},
		{"both inactive", []TicketTypeInput{
			{Code: "incident", Prefix: "CS", Active: false},
			{Code: "development", Prefix: "DEV", Active: false},
		}, ErrTicketTypesEmpty},
		{"inactive default", []TicketTypeInput{
			{Code: "incident", Prefix: "CS", Active: false, IsDefault: true},
			{Code: "development", Prefix: "DEV", Active: true},
		}, ErrTicketTypeDefault},
		{"two defaults", []TicketTypeInput{
			{Code: "incident", Prefix: "CS", Active: true, IsDefault: true},
			{Code: "development", Prefix: "DEV", Active: true, IsDefault: true},
		}, ErrTicketTypeDefault},
		{"no default", []TicketTypeInput{
			{Code: "incident", Prefix: "CS", Active: true},
			{Code: "development", Prefix: "DEV", Active: true},
		}, ErrTicketTypeDefault},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.UpdateTicketTypes(test.input, admin); !errors.Is(err, test.key) {
				t.Fatalf("se esperaba %v y llegó %v", test.key, err)
			}
		})
	}
}
