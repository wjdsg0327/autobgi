package warehouse

// RepoData 是 JSON 文件的最外层结构
type RepoData struct {
	Time    string  `json:"time"`    // 时间戳
	URL     string  `json:"url"`     // 下载链接
	File    string  `json:"file"`    // 文件名
	Indexes []Index `json:"indexes"` // 索引列表
}

// Index 表示目录或文件的通用结构
type Index struct {
	Name        string   `json:"name"`                  // 目录或文件名称
	Type        string   `json:"type"`                  // 类型："directory" 或 "file"
	Version     string   `json:"version,omitempty"`     // 版本号（通常文件才有）
	Author      string   `json:"author,omitempty"`      // 主要作者
	Authors     []Author `json:"authors,omitempty"`     // 作者列表
	Description string   `json:"description,omitempty"` // 路线/文件描述信息
	Tags        []string `json:"tags,omitempty"`        // 标签列表
	LastUpdated string   `json:"lastUpdated,omitempty"` // 最后更新时间
	SavedFiles  []string `json:"saved_files,omitempty"` // 已保存的文件列表（如果是目录）
	Children    []Index  `json:"children,omitempty"`    // 子目录/文件列表（递归结构）
}

// Author 表示文件作者的信息
type Author struct {
	Name string `json:"name"`           // 作者名字
	Link string `json:"link,omitempty"` // 作者的个人主页链接（不一定每个都有）
}
