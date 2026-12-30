package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

type testCase struct {
	name          string
	form          models.ControlForm
	expectFailure bool
}

func buildTestCases() []testCase {
	passphrase := "test"
	agtuuid := "test"
	return []testCase{
		{"write_file", models.WriteFile{B64zlib: mustB64ZlibFixture(), Path: "test.txt"}, false},
		{"get_peers", models.GetPeers{}, false},
		{"get_routes", models.GetRoutes{}, false},
		{"get_config", models.GetConfig{}, false},
		{"get_key_metadata", models.GetKeyMetadata{}, false},
		{"create_user_key", models.CreateUserKey{Objuuid: "test", Passphrase: &passphrase, Agtuuid: &agtuuid}, false},
		{"sync_process_ok", models.SyncProcess{Command: models.NewCommandArgSingle("ls /"), Timeout: 15}, false},
		{"sync_process_bad", models.SyncProcess{Command: models.NewCommandArgMulti([]string{"bad", "command"}), Timeout: 15}, true},
		{"load_file_ok", models.LoadFile{Path: "test.txt"}, false},
		{"load_file_bad", models.LoadFile{Path: "test_bad.txt"}, true},
	}
}

// mustB64ZlibFixture compresses the canonical test payload used by test.rs/test.py.
func mustB64ZlibFixture() string {
	form, err := executor.LoadFormFromBytes([]byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890"))
	if err != nil {
		return ""
	}
	return form.B64zlib
}

// CmdTest runs synthetic control-form integration tests against each agent
// UUID in the comma-separated destinations list.
func CmdTest(client *executor.AgentClient, destinations string, timeoutSecs uint64, verbose, printOnFailure bool) error {
	var dests []string
	for _, d := range strings.Split(destinations, ",") {
		d = strings.TrimSpace(d)
		if d != "" {
			dests = append(dests, d)
		}
	}
	if len(dests) == 0 {
		return fmt.Errorf("no destinations provided")
	}

	passed, failed := 0, 0
	for _, dest := range dests {
		for i, tc := range buildTestCases() {
			ticket := models.NewControlFormTicket(tc.form)
			ticket.Dst = dest
			ticket.Tracing = true
			resp, err := client.SendTicket(ticket)
			if err != nil {
				fmt.Printf("FAIL %s test %d (%s): send error: %v\n", dest, i, tc.name, err)
				failed++
				continue
			}
			result := PollTicket(client, resp, timeoutSecs)

			var formErr *string
			if fe, ok := formError(result.Form); ok {
				formErr = fe
			}
			ok := result.ServiceTime != nil && (tc.expectFailure || (result.Error == nil && formErr == nil))

			if verbose || (!ok && printOnFailure) {
				raw, _ := json.MarshalIndent(result, "", "  ")
				fmt.Println(string(raw))
			}

			if ok {
				fmt.Printf("ok %s test %d (%s)\n", dest, i, tc.name)
				passed++
			} else {
				ticketErr := ""
				if result.Error != nil {
					ticketErr = *result.Error
				}
				fErr := ""
				if formErr != nil {
					fErr = *formErr
				}
				fmt.Printf("FAIL %s test %d (%s): ticket_error=%q, form_error=%q\n", dest, i, tc.name, ticketErr, fErr)
				failed++
			}
		}
	}

	fmt.Printf("%d passed; %d failed\n", passed, failed)
	if failed > 0 {
		return fmt.Errorf("%d test(s) failed", failed)
	}
	return nil
}

func formError(form models.ControlForm) (*string, bool) {
	switch f := form.(type) {
	case models.LoadFile:
		return f.Error, true
	case models.WriteFile:
		return f.Error, true
	case models.SyncProcess:
		return f.Error, true
	case models.GetPeers:
		return f.Error, true
	case models.GetRoutes:
		return f.Error, true
	case models.GetConfig:
		return f.Error, true
	case models.GetKeyMetadata:
		return f.Error, true
	case models.CreateUserKey:
		return f.Error, true
	}
	return nil, false
}
