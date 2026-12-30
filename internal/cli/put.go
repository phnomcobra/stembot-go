package cli

import (
	"fmt"
	"time"

	"github.com/phnomcobra/stembot-go/internal/executor"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// CmdPut transfers a file from (local or remote) srcPath to (local or
// remote) dstPath.
func CmdPut(client *executor.AgentClient, srcPath, dstPath string, timeoutSecs uint64, srcAgtuuid, dstAgtuuid string) error {
	fmt.Println(Border70())
	fmt.Println("Transfer Details:")
	if srcAgtuuid != "" {
		fmt.Printf("  Source:      %s:%s\n", srcAgtuuid, srcPath)
	} else {
		fmt.Printf("  Source:      local:%s\n", srcPath)
	}
	if dstAgtuuid != "" {
		fmt.Printf("  Destination: %s:%s\n", dstAgtuuid, dstPath)
	} else {
		fmt.Printf("  Destination: local:%s\n", dstPath)
	}

	readStart := time.Now()
	var loadForm models.LoadFile
	var readErr *string
	if srcAgtuuid != "" {
		fmt.Printf("Reading from %s:%s...\n", srcAgtuuid, srcPath)
		ticket := models.NewControlFormTicket(models.LoadFile{Path: srcPath})
		ticket.Dst = srcAgtuuid
		resp, err := client.SendTicket(ticket)
		if err != nil {
			return err
		}
		result := PollTicket(client, resp, timeoutSecs*2)
		if f, ok := result.Form.(models.LoadFile); ok {
			loadForm = f
		}
	} else {
		fmt.Printf("Reading from local:%s...\n", srcPath)
		loadForm = executor.LoadFileToForm(models.LoadFile{Path: srcPath})
	}
	readElapsed := time.Since(readStart).Seconds()
	readErr = loadForm.Error

	fmt.Println("File Information:")
	if loadForm.Size != nil {
		fmt.Printf("  Size: %s\n", FormatBytes(float64(*loadForm.Size)))
	}
	if loadForm.Md5sum != nil {
		fmt.Printf("  MD5:  %s\n", *loadForm.Md5sum)
	}

	var writeErr *string
	writeElapsed := 0.0
	if readErr == nil {
		writeStart := time.Now()
		writeForm := models.WriteFile{B64zlib: deref(loadForm.B64zlib), Path: dstPath, Size: loadForm.Size, Md5sum: loadForm.Md5sum}
		if dstAgtuuid != "" {
			fmt.Printf("Writing to %s:%s...\n", dstAgtuuid, dstPath)
			ticket := models.NewControlFormTicket(writeForm)
			ticket.Dst = dstAgtuuid
			resp, err := client.SendTicket(ticket)
			if err != nil {
				return err
			}
			result := PollTicket(client, resp, timeoutSecs*2)
			if f, ok := result.Form.(models.WriteFile); ok {
				writeErr = f.Error
			}
		} else {
			fmt.Printf("Writing to local:%s...\n", dstPath)
			result := executor.WriteFileFromForm(writeForm)
			writeErr = result.Error
		}
		writeElapsed = time.Since(writeStart).Seconds()
	}

	fmt.Println("Timing Information:")
	fmt.Printf("  Read:  %.3fs\n", readElapsed)
	fmt.Printf("  Write: %.3fs\n", writeElapsed)
	fmt.Printf("  Total: %.3fs\n", readElapsed+writeElapsed)

	if readErr != nil || writeErr != nil {
		fmt.Println("Errors Occurred:")
		if readErr != nil {
			fmt.Printf("  Read error:  %s\n", *readErr)
		}
		if writeErr != nil {
			fmt.Printf("  Write error: %s\n", *writeErr)
		}
	} else {
		fmt.Println("Transfer Complete")
	}
	fmt.Println(Border70())
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
