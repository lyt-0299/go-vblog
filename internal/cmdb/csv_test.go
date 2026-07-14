package cmdb

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

func TestParseHostCSVReportsHumanRowNumbers(t *testing.T) {
	input := `hostname,private_ip,public_ip,os,environment,owner_id
web-01,10.0.0.1,,Rocky Linux,prod,7
web-02,not-an-ip,,Rocky Linux,prod,8
web-01,10.0.0.3,,Rocky Linux,prod,9
`
	rows, rowErrors, err := ParseHostCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one valid row, got %d", len(rows))
	}
	if len(rowErrors) != 2 || rowErrors[0].Row != 3 || rowErrors[1].Row != 4 {
		t.Fatalf("unexpected row errors: %#v", rowErrors)
	}
}

func TestParseHostCSVUsesTheSameHostnameAndIPNormalization(t *testing.T) {
	input := `hostname,private_ip,public_ip,os,environment,owner_id
API-PROD-01,2001:0db8:0:0::1,192.0.2.10,Rocky Linux,PROD,7
`
	rows, rowErrors, err := ParseHostCSV(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(rowErrors) != 0 || len(rows) != 1 {
		t.Fatalf("rows=%+v errors=%+v", rows, rowErrors)
	}
	row := rows[0]
	if row.hostname != "api-prod-01" || row.privateIP != "2001:db8::1" || row.publicIP != "192.0.2.10" || row.environment != "prod" {
		t.Fatalf("row=%+v", row)
	}
}

func TestParseHostCSVRejectsInvalidHostname(t *testing.T) {
	input := `hostname,private_ip,public_ip,os,environment,owner_id
bad_name,10.0.0.1,,Rocky Linux,prod,7
`
	rows, rowErrors, err := ParseHostCSV(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 || len(rowErrors) != 1 || rowErrors[0].Field != "hostname" {
		t.Fatalf("rows=%+v errors=%+v", rows, rowErrors)
	}
}

func TestImportHostsValidatesWholeBatchBeforeWriting(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, csvTestLogger())
	input := `hostname,private_ip,public_ip,os,environment,owner_id
web-01,10.0.0.1,,Rocky Linux,prod,7
test-01,10.0.0.2,,Rocky Linux,test,8
`
	result, err := service.ImportHosts(context.Background(), strings.NewReader(input), []string{"prod"})
	if err != nil {
		t.Fatalf("import hosts: %v", err)
	}
	if len(result.Errors) != 1 || result.Errors[0].Row != 3 {
		t.Fatalf("unexpected validation result: %#v", result)
	}
	if len(repo.batch) != 0 {
		t.Fatalf("expected no partial writes, got %#v", repo.batch)
	}
}

func TestImportHostsCreatesValidBatch(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, csvTestLogger())
	input := `hostname,private_ip,public_ip,os,environment,owner_id
WEB-01,10.0.0.1,,Rocky Linux,prod,7
web-02,10.0.0.2,,Rocky Linux,prod,8
`
	result, err := service.ImportHosts(context.Background(), strings.NewReader(input), []string{"prod"})
	if err != nil {
		t.Fatalf("import hosts: %v", err)
	}
	if result.Created != 2 || len(repo.batch) != 2 {
		t.Fatalf("unexpected import result=%#v created=%#v", result, repo.batch)
	}
	if repo.batch[0].Hostname != "web-01" || repo.batch[0].ExternalID != "web-01" {
		t.Fatalf("expected normalized manual identity, got %#v", repo.batch[0])
	}
}

func TestImportHostsCountsRowsInsteadOfFieldErrors(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, csvTestLogger())
	input := `hostname,private_ip,public_ip,os,environment,owner_id
bad_name,not-an-ip,,Rocky Linux,prod,7
`
	result, err := service.ImportHosts(context.Background(), strings.NewReader(input), []string{"prod"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Errors) != 2 || result.Created != 0 {
		t.Fatalf("result=%+v", result)
	}
}

func TestImportHostsMapsDuplicateBatchToConflict(t *testing.T) {
	repo := &scopeRepository{createBatchErr: ErrHostAlreadyExists}
	service := NewService(repo, csvTestLogger())
	input := `hostname,private_ip,public_ip,os,environment,owner_id
web-01,10.0.0.1,,Rocky Linux,prod,7
`
	_, err := service.ImportHosts(context.Background(), strings.NewReader(input), []string{"prod"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("error=%v", err)
	}
}

func TestImportHostsRejectsInputBeyondByteLimit(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, csvTestLogger())
	input := "hostname,private_ip,public_ip,os,environment,owner_id\n" +
		"web-01,10.0.0.1,," + strings.Repeat("x", MaxImportBytes) + ",prod,7\n"
	_, err := service.ImportHosts(context.Background(), strings.NewReader(input), []string{"prod"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest || len(repo.batch) != 0 {
		t.Fatalf("error=%v batch=%d", err, len(repo.batch))
	}
}

func csvTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
