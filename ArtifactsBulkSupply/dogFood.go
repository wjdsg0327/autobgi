package ArtifactsBulkSupply

import (
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/tools"
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DogFood 狗粮批发js相关代码
type DogFood struct {
}

// ReadTodayLine 严格读取当前账户当天的狗粮批发线路。
// 自动化条件使用该方法，目标文件不存在时返回未知，不回退到其他账户的记录文件。
func (d *DogFood) ReadTodayLine(now time.Time) (string, error) {
	fileName := "默认账户"
	if config.Cfg.Account.IsMultiUser {
		fileName = config.Cfg.Account.Uid
	}
	recordsDir, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", "AAA-Artifacts-Bulk-Supply", "records")
	if err != nil {
		return "", err
	}
	filePath := filepath.Join(recordsDir, fileName+".txt")
	file, err := os.Open(filepath.Clean(filePath))
	if err != nil {
		return "", err
	}
	defer file.Close()

	today := now.Format("2006/01/02")
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, "日期:"+today) {
			continue
		}
		// 记录格式同时存在“运行路线A”和“收尾额外B”等版本，只提取路线字段后的 A/B。
		return extractDogFoodLine(line), nil
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", nil
}

// extractDogFoodLine 从当天记录中提取明确的 A/B 路线标记，避免误读其他文本中的英文字符。
func extractDogFoodLine(line string) string {
	match := regexp.MustCompile(`(?i)(?:额外|路线)([AB])(?:[^A-Za-z]|$)`).FindStringSubmatch(line)
	if len(match) < 2 {
		return ""
	}
	return strings.ToUpper(match[1])
}

// 查询今天狗粮批发是什么线路
func (d *DogFood) DogFoodIsAOrB() string {
	autoLog.Sugar.Infof("狗粮批发线路查询")
	fileName := "默认账户"
	if config.Cfg.Account.IsMultiUser {
		fileName = config.Cfg.Account.Uid
		autoLog.Sugar.Infof("批发是多用户,查询文件：%s.txt", fileName)
	} else {
		autoLog.Sugar.Infof("不是多用户，查询默认账户")
	}

	filePath := filepath.Clean(fmt.Sprintf("%s\\User\\JsScript\\AAA-Artifacts-Bulk-Supply\\records\\%s.txt", config.Cfg.BetterGIAddress, fileName))
	file, err := os.Open(filePath)
	if err != nil {
		autoLog.Sugar.Errorf("狗粮批发txt打开失败，err:%v", err)
		autoLog.Sugar.Infof("获取当前目录下所有 .txt 文件")
		files, err := filepath.Glob(fmt.Sprintf("%s\\User\\JsScript\\AAA-Artifacts-Bulk-Supply\\records\\*.txt", config.Cfg.BetterGIAddress))
		if err != nil {
			autoLog.Sugar.Errorf("狗粮批发没有找到任何文件")
			return ""
		}
		if len(files) == 0 {
			autoLog.Sugar.Errorf("未找到任何txt文件")
			return ""
		}
		autoLog.Sugar.Infof("找到txt文件：%s", filepath.Base(files[0]))
		filePath = filepath.Clean(fmt.Sprintf("%s\\User\\JsScript\\AAA-Artifacts-Bulk-Supply\\records\\%s", config.Cfg.BetterGIAddress, filepath.Base(files[0])))
		file, err = os.Open(filePath)
		if err != nil {
			autoLog.Sugar.Errorf("狗粮批发txt打开失败，err:%v", err)
			return ""
		}
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)

	//格式化今天的日期
	today := time.Now().Format("2006/01/02")

	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "日期:"+today) {
			autoLog.Sugar.Infof("今天的狗粮批发线路是:%s", line)
			//Notice.SentText(fmt.Sprintf("今天的狗粮批发线路是:%s", line))
			if strings.Contains(line, "A") {
				autoLog.Sugar.Infof("今天的狗粮批发线路是A")
				return "A"
			} else if strings.Contains(line, "B") {
				autoLog.Sugar.Infof("今天的狗粮批发线路是B")
				return "B"
			} else {
				autoLog.Sugar.Errorf("今天的狗粮批发线路查询失败，未找到A或B")
				//Notice.SentText("今天的狗粮批发线路查询失败，未找到A或B")
				return ""
			}
		}

	}
	if err := scanner.Err(); err != nil {
		autoLog.Sugar.Errorf("狗粮批发txt读取失败，err:%v", err)
		return ""
	}
	return ""

}

// 将识别到的联机狗粮经验合并到当天的批发记录。
func (d *DogFood) WriteDogFoodNum(num string) string {
	return d.writeRecordValue("狗粮经验", num, true)
}

// 将识别到的联机摩拉合并到当天的批发记录。
func (d *DogFood) WriteDogFoodMoraNum(num string) string {
	return d.writeRecordValue("摩拉", num, false)
}

// 打开当前账号对应的批发记录，找不到时沿用旧逻辑回退到第一个记录文件。
func (d *DogFood) openRecordFile() (string, *os.File, error) {
	fileName := "默认账户"
	if config.Cfg.Account.IsMultiUser {
		fileName = config.Cfg.Account.Uid
		autoLog.Sugar.Infof("批发是多用户,查询文件：%s.txt", fileName)
	} else {
		autoLog.Sugar.Infof("不是多用户，查询默认账户")
	}

	recordsDir, err := bgipath.ResolveBetterGIUserSubpath(config.Cfg.BetterGIAddress, "JsScript", "AAA-Artifacts-Bulk-Supply", "records")
	if err != nil {
		return "", nil, err
	}
	filePath := filepath.Clean(filepath.Join(recordsDir, fileName+".txt"))
	file, err := os.Open(filePath)
	if err == nil {
		return filePath, file, nil
	}

	autoLog.Sugar.Errorf("狗粮批发txt打开失败，err:%v", err)
	autoLog.Sugar.Infof("获取当前目录下所有 .txt 文件")
	files, globErr := filepath.Glob(filepath.Join(recordsDir, "*.txt"))
	if globErr != nil {
		autoLog.Sugar.Errorf("狗粮批发没有找到任何文件")
		return "", nil, globErr
	}
	if len(files) == 0 {
		autoLog.Sugar.Errorf("未找到任何txt文件")
		return "", nil, os.ErrNotExist
	}

	autoLog.Sugar.Infof("找到txt文件：%s", filepath.Base(files[0]))
	filePath = filepath.Clean(files[0])
	file, err = os.Open(filePath)
	if err != nil {
		autoLog.Sugar.Errorf("狗粮批发txt打开失败，err:%v", err)
		return "", nil, err
	}
	return filePath, file, nil
}

// 更新当天记录中的经验或摩拉，并保留原有的记录格式和异常回退行为。
func (d *DogFood) writeRecordValue(field, num string, notifyExperience bool) string {
	autoLog.Sugar.Infof("批发写入%s：%s", field, num)
	filePath, file, err := d.openRecordFile()
	if err != nil {
		return ""
	}
	defer file.Close()

	// 使用与批发脚本一致的日期格式，只修改当天已有的记录行。
	today := time.Now().Format("2006/01/02")
	valuePattern := regexp.MustCompile(regexp.QuoteMeta(field) + `(-?\d+)`)
	nanPattern := regexp.MustCompile(regexp.QuoteMeta(field) + `NaN`)
	var buf bytes.Buffer
	updated := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, "日期:"+today) {
			buf.WriteString(line + "\n")
			continue
		}

		autoLog.Sugar.Infof("批发:%s", line)
		match := valuePattern.FindStringSubmatch(line)
		if len(match) > 1 {
			autoLog.Sugar.Infof("找到%s数字：%s", field, match[1])
			oldValue, _ := strconv.Atoi(match[1])
			newValue, _ := strconv.Atoi(num)
			sum := strconv.Itoa(oldValue + newValue)
			newText := valuePattern.ReplaceAllString(line, field+sum)
			buf.WriteString(newText + "\n")
			updated = true

			// 经验沿用原有通知，摩拉只更新记录，避免重复发送脚本已经发送的收益通知。
			if field == "狗粮经验" && notifyExperience {
				message := fmt.Sprintf("批发:[%d]和联机狗粮:[%d]相加等于：%s", oldValue, newValue, sum)
				autoLog.Sugar.Infof("%s", message)
				Notice.SentText(message, config.Cfg.Notice.Type)
			} else {
				autoLog.Sugar.Infof("批发%s:[%d]和联机%s:[%d]相加等于：%s", field, oldValue, field, newValue, sum)
			}
			continue
		}

		// 兼容记录中曾经出现的 NaN，占位值直接替换为本次收益。
		if nanPattern.MatchString(line) {
			newText := nanPattern.ReplaceAllString(line, field+num)
			buf.WriteString(newText + "\n")
			updated = true
			if field == "狗粮经验" && notifyExperience {
				message := fmt.Sprintf("批发:[%s]和联机狗粮:[%s]相加等于：%s", "识别错误", num, num)
				autoLog.Sugar.Infof("%s", message)
				Notice.SentText(message, config.Cfg.Notice.Type)
				go func(revenue string) {
					UpdateRevenue(revenue)
				}(num)
			} else {
				autoLog.Sugar.Infof("批发%s识别错误，直接写入联机收益：%s", field, num)
			}
			continue
		}

		// 当天记录缺少目标字段时保持原行，不虚构新的字段或路线。
		buf.WriteString(line + "\n")
	}
	if err := scanner.Err(); err != nil {
		autoLog.Sugar.Errorf("狗粮批发txt读取失败，err:%v", err)
		return ""
	}
	// 当天没有可更新的记录时不重写文件，避免产生无意义的文件变更。
	if !updated {
		autoLog.Sugar.Warnf("今天没有找到可更新的%s记录", field)
		return ""
	}
	if err := os.WriteFile(filePath, buf.Bytes(), 0644); err != nil {
		autoLog.Sugar.Errorf("狗粮批发txt写入失败，err:%v", err)
	}
	return ""
}

func UpdateRevenue(num string) {
	decrypt, err2 := tools.Decrypt(config.Cfg.Account.SecretKey)
	if err2 != nil {
		return
	}

	resp, err := http.Post(fmt.Sprintf("http://%s/api/updateRevenue/"+config.Cfg.Account.Uid+"/"+num, decrypt), "application/json", nil)
	if err != nil {
		autoLog.Sugar.Error("更新收益失败:", err)
		return
	}
	//读取返回
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		autoLog.Sugar.Error("更新收益失败:", err)
	}
	autoLog.Sugar.Infof("更新收益:%s", string(body))

	defer resp.Body.Close()

}
