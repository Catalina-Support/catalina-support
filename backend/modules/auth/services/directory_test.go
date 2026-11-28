package services

import (
	"testing"

	"github.com/go-ldap/ldap/v3"

	"catalina-support/backend/shared/config"
)

func TestObjectGUIDBinaryConvertsToCanonicalFormat(t *testing.T) {
	raw := []byte{0x33, 0x22, 0x11, 0x00, 0x55, 0x44, 0x77, 0x66, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	if got := guidCanonical(raw); got != "00112233-4455-6677-8899-aabbccddeeff" {
		t.Fatalf("GUID canónico inesperado: %q", got)
	}
	if got := guidCanonical(raw[:15]); got != "" {
		t.Fatalf("un objectGUID incompleto no debe persistirse: %q", got)
	}
}

func TestLDAPAccountPreservesTextualIdentifier(t *testing.T) {
	client := NewLDAP(config.Directory{AttrUsername: "uid", AttrEmail: "mail", AttrName: "givenName", AttrLastName: "sn", AttrID: "uid"})
	input := &ldap.Entry{DN: "uid=ana,dc=example", Attributes: []*ldap.EntryAttribute{
		{Name: "uid", Values: []string{"ana"}}, {Name: "mail", Values: []string{"ana@example.com"}},
		{Name: "givenName", Values: []string{"Ana"}}, {Name: "sn", Values: []string{"Pérez"}},
	}}
	account := client.account(input)
	if account.ExternalID != "ana" || account.Username != "ana" {
		t.Fatalf("identidad textual inesperada: %#v", account)
	}
}

func TestLDAPFilterCombinesBaseUserAndEmailWithoutInterpolatingText(t *testing.T) {
	client := NewLDAP(config.Directory{
		UserFilter: "(&(objectClass=user)(!(disabled=true)))", AttrUsername: "sAMAccountName", AttrEmail: "mail",
	})
	filter, atributo := client.filterOfSearch(`jcestevez*)(mail=*)`, false)
	expected := `(&(&(objectClass=user)(!(disabled=true)))(|(sAMAccountName=jcestevez\2a\29\28mail=\2a\29)(mail=jcestevez\2a\29\28mail=\2a\29)))`
	if atributo != "sAMAccountName" || filter != expected {
		t.Fatalf("filtro LDAP inesperado: %q (%s)", filter, atributo)
	}
	partial, _ := client.filterOfSearch("jce", true)
	if partial != `(&(&(objectClass=user)(!(disabled=true)))(|(sAMAccountName=*jce*)(mail=*jce*)))` {
		t.Fatalf("filtro parcial inesperado: %q", partial)
	}
}
