package store

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"

	"github.com/W0n9/BUCTNet-Login/logger"
	"github.com/W0n9/BUCTNet-Login/model"
)

const (
	accountDirName  = ".BUCTNet-Login"
	accountFileName = "account.json"
	// legacyAccountDirName 是 v1.1.x 及更早版本使用的目录，仅用于读取迁移。
	legacyAccountDirName = ".srun"
)

var RootPath string

// SetAccount 设置账号信息
func SetAccount(username, password string) (err error) {
	return WriteAccount(&model.Account{
		Username: username,
		Password: password,
	})
}

// ReadAccount 读取账号信息
func ReadAccount() (account *model.Account, err error) {
	file, err := openAccountFileForRead()
	if err != nil {
		logger.Debugf("打开账号文件错误, %s,", err)
		return
	}
	defer file.Close()

	err = json.NewDecoder(base64.NewDecoder(base64.RawStdEncoding, file)).Decode(&account)
	return
}

// openAccountFileForRead 优先读取当前路径；仅当新文件不存在时回退到旧版本路径，
// 使旧版本用户升级后无需重新配置账号。
func openAccountFileForRead() (*os.File, error) {
	file, err := OpenAccountFile(os.O_RDONLY)
	if err == nil || !os.IsNotExist(err) {
		return file, err
	}
	return os.OpenFile(filepath.Join(RootPath, legacyAccountDirName, accountFileName), os.O_RDONLY, 0600)
}

// OpenAccountFile 打开账号文件
func OpenAccountFile(flag int) (file *os.File, err error) {
	accountFilename, err := getAccountFilename()
	if err != nil {
		return
	}
	return os.OpenFile(accountFilename, flag, 0600)
}

// WriteAccount 写入账号信息
func WriteAccount(account *model.Account) (err error) {
	file, err := OpenAccountFile(os.O_CREATE | os.O_TRUNC | os.O_WRONLY)
	if err != nil {
		logger.Debugf("打开账号文件错误, %s", err)
		return
	}

	defer file.Close()

	enc := base64.NewEncoder(base64.RawStdEncoding, file)
	err = json.NewEncoder(enc).Encode(account)
	if err != nil {
		return err
	}
	return enc.Close()
}

// getAccountFilename 获取账号文件路径
func getAccountFilename() (fileSrc string, err error) {
	storageDir := filepath.Join(RootPath, accountDirName)
	if _, sErr := os.Stat(storageDir); sErr != nil {
		// 目录内含凭据，权限收紧到 0700。
		if mErr := os.MkdirAll(storageDir, 0700); mErr != nil {
			logger.Debugf("mkdir `%s` error, %s", storageDir, mErr)
			return
		}
	}
	fileSrc = filepath.Join(storageDir, accountFileName)
	return
}

func init() {
	curUser, gErr := user.Current()
	if gErr != nil {
		logger.Fatal("无法读取账户信息, 请重新设置账户信息")
	} else {
		RootPath = curUser.HomeDir
	}
}
