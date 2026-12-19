package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestDocumentLifecycleThroughAPI(t *testing.T) {
	ts := testServer(t, "")
	base := ts.URL + "/api/v1"

	clientResponse := do(t, http.MethodPost, base+"/clients", `{"name":"Lifecycle Test"}`, jsonHdr)
	var client struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(clientResponse.Body).Decode(&client); err != nil {
		t.Fatal(err)
	}
	if clientResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create client: status %d", clientResponse.StatusCode)
	}

	create := func(reference string) string {
		t.Helper()
		response := do(t, http.MethodPost, base+"/documents",
			`{"type":"quotation","clientId":"`+client.ID+`","reference":"`+reference+`","lines":[{"description":"Repair","qty":1,"unitPriceCents":12500}]}`,
			jsonHdr)
		var doc struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(response.Body).Decode(&doc); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusCreated {
			t.Fatalf("create draft: status %d", response.StatusCode)
		}
		return doc.ID
	}
	issue := func(id string) {
		t.Helper()
		response := do(t, http.MethodPost, base+"/documents/"+id+"/issue", "", nil)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("issue document: status %d", response.StatusCode)
		}
	}

	archivedDraft := create("Archive this")
	archiveResponse := do(t, http.MethodPost, base+"/documents/"+archivedDraft+"/archive", "", nil)
	var archivedFirst map[string]any
	if err := json.NewDecoder(archiveResponse.Body).Decode(&archivedFirst); err != nil {
		t.Fatal(err)
	}
	if archiveResponse.StatusCode != http.StatusOK || archivedFirst["archivedAt"] == nil {
		t.Fatalf("archive draft: status=%d value=%v", archiveResponse.StatusCode, archivedFirst)
	}
	archiveRetry := do(t, http.MethodPost, base+"/documents/"+archivedDraft+"/archive", "", nil)
	var archivedAgain map[string]any
	if err := json.NewDecoder(archiveRetry.Body).Decode(&archivedAgain); err != nil {
		t.Fatal(err)
	}
	if archiveRetry.StatusCode != http.StatusOK || archivedAgain["updatedAt"] != archivedFirst["updatedAt"] || archivedAgain["archivedAt"] != archivedFirst["archivedAt"] {
		t.Fatalf("archive retry changed timestamps: first=%v retry=%v", archivedFirst, archivedAgain)
	}
	archivedResponse := do(t, http.MethodGet, base+"/documents/archived", "", nil)
	var archived []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(archivedResponse.Body).Decode(&archived); err != nil {
		t.Fatal(err)
	}
	if len(archived) != 1 || archived[0].ID != archivedDraft {
		t.Fatalf("archived documents: %v", archived)
	}
	restoreResponse := do(t, http.MethodPost, base+"/documents/"+archivedDraft+"/restore", "", nil)
	var restoredFirst map[string]any
	if err := json.NewDecoder(restoreResponse.Body).Decode(&restoredFirst); err != nil {
		t.Fatal(err)
	}
	if restoreResponse.StatusCode != http.StatusOK || restoredFirst["archivedAt"] != nil {
		t.Fatalf("restore draft: status=%d value=%v", restoreResponse.StatusCode, restoredFirst)
	}
	restoreRetry := do(t, http.MethodPost, base+"/documents/"+archivedDraft+"/restore", "", nil)
	var restoredAgain map[string]any
	if err := json.NewDecoder(restoreRetry.Body).Decode(&restoredAgain); err != nil {
		t.Fatal(err)
	}
	if restoreRetry.StatusCode != http.StatusOK || restoredAgain["updatedAt"] != restoredFirst["updatedAt"] || restoredAgain["archivedAt"] != nil {
		t.Fatalf("restore retry changed timestamps: first=%v retry=%v", restoredFirst, restoredAgain)
	}
	deleteWithoutConfirmation := do(t, http.MethodDelete, base+"/documents/"+archivedDraft, `{"confirm":false}`, jsonHdr)
	if deleteWithoutConfirmation.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete without confirmation: status %d", deleteWithoutConfirmation.StatusCode)
	}
	deleteResponse := do(t, http.MethodDelete, base+"/documents/"+archivedDraft, `{"confirm":true}`, jsonHdr)
	if deleteResponse.StatusCode != http.StatusOK {
		t.Fatalf("delete confirmed draft: status %d", deleteResponse.StatusCode)
	}
	deleteRetry := do(t, http.MethodDelete, base+"/documents/"+archivedDraft, `{"confirm":true}`, jsonHdr)
	if deleteRetry.StatusCode != http.StatusNotFound {
		t.Fatalf("repeated draft DELETE=%d, want 404", deleteRetry.StatusCode)
	}
	deleteRetry.Body.Close()

	statusQuote := create("Status retry")
	issue(statusQuote)
	accept := do(t, http.MethodPost, base+"/documents/"+statusQuote+"/status", `{"status":"accepted"}`, jsonHdr)
	if accept.StatusCode != http.StatusOK {
		t.Fatalf("accept quotation status=%d", accept.StatusCode)
	}
	accept.Body.Close()
	acceptRetry := do(t, http.MethodPost, base+"/documents/"+statusQuote+"/status", `{"status":"accepted"}`, jsonHdr)
	if acceptRetry.StatusCode != http.StatusBadRequest {
		t.Fatalf("duplicate document status transition=%d, want 400", acceptRetry.StatusCode)
	}
	acceptRetry.Body.Close()

	quoteID := create("Revise and replace")
	issue(quoteID)
	editWithoutConfirmation := do(t, http.MethodPut, base+"/quotations/"+quoteID+"/revision",
		`{"scope":"Updated scope","confirm":false}`, jsonHdr)
	if editWithoutConfirmation.StatusCode != http.StatusBadRequest {
		t.Fatalf("revision without confirmation: status %d", editWithoutConfirmation.StatusCode)
	}
	editResponse := do(t, http.MethodPut, base+"/quotations/"+quoteID+"/revision",
		`{"scope":"Updated scope","confirm":true}`, jsonHdr)
	if editResponse.StatusCode != http.StatusOK {
		t.Fatalf("confirmed in-place revision: status %d", editResponse.StatusCode)
	}
	historyResponse := do(t, http.MethodGet, base+"/quotations/"+quoteID+"/revisions", "", nil)
	var revisions []struct {
		Snapshot struct {
			Scope string `json:"scope"`
		} `json:"snapshot"`
	}
	if err := json.NewDecoder(historyResponse.Body).Decode(&revisions); err != nil {
		t.Fatal(err)
	}
	if historyResponse.StatusCode != http.StatusOK || len(revisions) != 1 || revisions[0].Snapshot.Scope != "" {
		t.Fatalf("revision history: status %d, revisions %v", historyResponse.StatusCode, revisions)
	}

	replacementResponse := do(t, http.MethodPost, base+"/quotations/"+quoteID+"/replacement", "", nil)
	var replacement struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(replacementResponse.Body).Decode(&replacement); err != nil {
		t.Fatal(err)
	}
	if replacementResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create replacement draft: status %d", replacementResponse.StatusCode)
	}
	retryResponse := do(t, http.MethodPost, base+"/quotations/"+quoteID+"/replacement", "", nil)
	var retry struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(retryResponse.Body).Decode(&retry); err != nil {
		t.Fatal(err)
	}
	if retryResponse.StatusCode != http.StatusCreated || retry.ID != replacement.ID {
		t.Fatalf("replacement retry created another draft: status=%d first=%s retry=%s", retryResponse.StatusCode, replacement.ID, retry.ID)
	}
	issue(replacement.ID)
	sourceResponse := do(t, http.MethodGet, base+"/documents/"+quoteID, "", nil)
	var source struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(sourceResponse.Body).Decode(&source); err != nil {
		t.Fatal(err)
	}
	if source.Status != "cancelled" {
		t.Fatalf("original quotation status after replacement issue = %q", source.Status)
	}
}
