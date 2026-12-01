// anx-storage-compress rewrites a stopped workspace's eligible SQLite values
// and local blobs using the same implementation as anx-core.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/storagecodec"
)

func main() {
	os.Exit(run())
}

func run() int {
	root := flag.String("workspace", "", "workspace directory containing state.sqlite")
	blobs := flag.String("blob-root", "", "local blob directory (defaults to artifacts/content or artifacts)")
	status := flag.Bool("status", false, "show saved worker progress without changing the workspace")
	vacuum := flag.Bool("vacuum", false, "also drain the freelist if the database is in incremental mode")
	budget := flag.Duration("timeout", 2*time.Hour, "maximum runtime")
	flag.Parse()
	if *root == "" || *budget <= 0 {
		fmt.Fprintln(os.Stderr, "--workspace and a positive --timeout are required")
		return 2
	}
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, *budget)
	defer cancel()
	if *status {
		progress, err := storage.ReadStorageCompressionStatus(ctx, *root)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if len(progress) == 0 {
			fmt.Println("storage compression not installed")
			return 0
		}
		for _, p := range progress {
			fmt.Printf("class=%s done=%t visited=%d rewritten=%d bytes_before=%d bytes_after=%d", p.Class, p.Done, p.Visited, p.Rewritten, p.BytesBefore, p.BytesAfter)
			if p.Class != "local_blobs" {
				fmt.Printf(" rows_remaining=%d remaining_capped=%t", p.Remaining, p.RemainingCapped)
			}
			fmt.Println()
		}
		return 0
	}
	result, err := storage.CompressStorageOffline(ctx, *root, *blobs, *vacuum)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if result.Mode != storagecodec.On {
		if !storagecodec.StorageCompressionPhase2 {
			fmt.Printf("compression=%s no changes (offline packing ships in phase 2)\n", result.Mode)
			return 0
		}
		fmt.Printf("compression=%s no changes\n", result.Mode)
		return 0
	}
	for _, class := range result.Classes {
		fmt.Printf("class=%s payload_before=%d payload_after=%d payload_saved=%d dbstat_before=%d dbstat_after=%d dbstat_saved=%d\n",
			class.Class, class.PayloadBefore, class.PayloadAfter, class.PayloadBefore-class.PayloadAfter,
			class.PageBefore, class.PageAfter, class.PageBefore-class.PageAfter)
	}
	fmt.Printf("database_before=%d database_after=%d database_saved=%d auto_vacuum=%d vacuumed_pages=%d quick_check=ok\n",
		result.DatabaseBefore, result.DatabaseAfter, result.DatabaseBefore-result.DatabaseAfter, result.AutoVacuum, result.VacuumedPages)
	return 0
}
