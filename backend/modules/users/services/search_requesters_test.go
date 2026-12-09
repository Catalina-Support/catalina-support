package services

import (
	"strconv"
	"testing"
	"time"

	"catalina-support/backend/shared/auth"
)

func TestSearchRequestersByOrigin(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginLocal))

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	email := "search-" + sufijo + "@example.invalid"
	created, _, err := servicio.createRequesterWithoutAccess(email, "Search", "Person")
	if err != nil {
		t.Fatalf("no se pudo preparar la cuenta: %v", err)
	}

	local, err := servicio.SearchRequesters(created.Email, auth.OriginLocal, 10)
	if err != nil || len(local) == 0 {
		t.Fatalf("la búsqueda local debería encontrar la cuenta: %v %v", local, err)
	}
	if local[0].Origin != auth.OriginLocal {
		t.Fatalf("la búsqueda local devolvió otro origen: %+v", local[0])
	}

	active := true
	servicio.SetDirectory(directorioOfTest{active: true, people: []auth.DirectoryAccount{{
		Origin: auth.OriginAD, ExternalID: "ad-" + sufijo, Username: "ad-" + sufijo,
		Email: "ad-" + sufijo + "@example.invalid", Name: "Ada", LastName: "Directory", Active: &active,
	}}})
	ad, err := servicio.SearchRequesters("ada", auth.OriginAD, 10)
	if err != nil || len(ad) != 1 || ad[0].Origin != auth.OriginAD {
		t.Fatalf("la búsqueda AD debería devolver una persona activa: %v %v", ad, err)
	}

	inactive := false
	servicio.SetDirectory(directorioOfTest{active: true, people: []auth.DirectoryAccount{{
		Origin: auth.OriginAD, ExternalID: "ad-off", Username: "ad-off", Email: "off@example.invalid",
		Name: "Off", LastName: "Directory", Active: &inactive,
	}}})
	off, err := servicio.SearchRequesters("off", auth.OriginAD, 10)
	if err != nil || len(off) != 0 {
		t.Fatalf("la búsqueda AD no debe devolver personas inactivas: %v %v", off, err)
	}

	servicio.SetKeycloak(keycloakOfTest{active: true, person: auth.DirectoryAccount{
		Origin: auth.OriginKeycloak, ExternalID: "kc-" + sufijo, Username: "kc-" + sufijo,
		Email: "kc-" + sufijo + "@example.invalid", Name: "Key", LastName: "Cloak",
	}})
	kc, err := servicio.SearchRequesters("key", auth.OriginKeycloak, 10)
	if err != nil || len(kc) != 1 || kc[0].Origin != auth.OriginKeycloak {
		t.Fatalf("la búsqueda Keycloak debería devolver una persona: %v %v", kc, err)
	}
}
