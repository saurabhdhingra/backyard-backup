package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/saurabhdhingra/backyard-backup/internal/archiver"
	"github.com/saurabhdhingra/backyard-backup/internal/db"
	"github.com/saurabhdhingra/backyard-backup/internal/notify"
	"github.com/saurabhdhingra/backyard-backup/internal/storage"
	"github.com/spf13/cobra"
)

var backupCmd = &cobra.Command{
	Use:   "backup",
	Short: "Perform a database backup",
	Run: func(cmd *cobra.Command, args []string) {
		if err := RunBackup(); err != nil {
			fmt.Printf("Backup failed: %v\n", err)
			os.Exit(1)
		}
	},
}

// RunBackup performs the backup operation and returns an error if it fails.
// This function can be called directly by the scheduler without risk of os.Exit.
func RunBackup() (err error) {
	fmt.Println("Starting backup...")
	startTime := time.Now()

	// Tracked for the Slack notification, sent on both success and failure.
	dbType := AppConfig.Database.Type
	storageType := AppConfig.Storage.Type
	var destination string
	var size int64

	defer func() {
		if !AppConfig.Notify.Enabled || AppConfig.Notify.SlackWebhook == "" {
			return
		}
		notifier := notify.NewSlackNotifier(AppConfig.Notify.SlackWebhook)
		res := notify.BackupResult{
			Success:     err == nil,
			Database:    dbType,
			Storage:     storageType,
			Destination: destination,
			SizeBytes:   size,
			Duration:    time.Since(startTime),
			Err:         err,
		}
		if nerr := notifier.NotifyBackup(res); nerr != nil {
			fmt.Printf("Warning: failed to send Slack notification: %v\n", nerr)
		}
	}()

	// 1. Initialize Database
	dbConfig := db.Config{
		Type:     AppConfig.Database.Type,
		Host:     AppConfig.Database.Host,
		Port:     AppConfig.Database.Port,
		User:     AppConfig.Database.User,
		Password: AppConfig.Database.Password,
		DBName:   AppConfig.Database.DBName,
		DSN:      AppConfig.Database.DSN,
	}
	database, err := db.NewDatabase(dbConfig)
	if err != nil {
		return fmt.Errorf("initializing database: %w", err)
	}

	if err := database.Connect(); err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer database.Close()

	// 2. Initialize Storage
	storeConfig := storage.Config{
		Type:      AppConfig.Storage.Type,
		BasePath:  AppConfig.Storage.Path,
		Bucket:    AppConfig.Storage.Bucket,
		Region:    AppConfig.Storage.Region,
		AccessKey: AppConfig.Storage.AccessKey,
		SecretKey: AppConfig.Storage.SecretKey,
	}
	store, err := storage.NewStorage(storeConfig)
	if err != nil {
		return fmt.Errorf("initializing storage: %w", err)
	}

	// 3. Create Temp Directory
	tmpDir, err := os.MkdirTemp("", "backyard-backup")
	if err != nil {
		return fmt.Errorf("creating temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// 4. Dump Database
	fmt.Println("Dumping database...")
	dumpPath, err := database.Dump(tmpDir)
	if err != nil {
		return fmt.Errorf("dumping database: %w", err)
	}
	fmt.Printf("Database dumped to: %s\n", dumpPath)

	finalPath := dumpPath

	// 5. Compress if enabled
	if AppConfig.Backup.Compression {
		fmt.Println("Compressing backup...")
		compressedPath := dumpPath + ".gz"
		if err := archiver.Compress(dumpPath, compressedPath); err != nil {
			return fmt.Errorf("compressing backup: %w", err)
		}
		finalPath = compressedPath
		fmt.Printf("Backup compressed to: %s\n", finalPath)
	}

	// Record the artifact size for the notification.
	if info, statErr := os.Stat(finalPath); statErr == nil {
		size = info.Size()
	}

	// 6. Upload to Storage
	fmt.Println("Uploading to storage...")
	remotePath := filepath.Base(finalPath)
	destination = remotePath
	if err := store.Upload(finalPath, remotePath); err != nil {
		return fmt.Errorf("uploading to storage: %w", err)
	}

	fmt.Printf("Backup completed successfully in %s\n", time.Since(startTime))
	return nil
}

func init() {
	rootCmd.AddCommand(backupCmd)
}
