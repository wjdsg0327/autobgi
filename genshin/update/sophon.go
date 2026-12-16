package genshinupdate

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/encoding/protowire"
)

const maxManifest = 128 << 20
const maxChunk = 64 << 20

type chunk struct {
	ID, MD5, CompressedMD5   string
	Offset, Compressed, Size int64
	Download                 downloadSpec
}
type gameFile struct {
	Name, MD5 string
	Size      int64
	Folder    bool
	Chunks    []chunk
}

// Sophon Patch proto3 结构，字段按官方线格式手写解析。
type SophonPatchProto struct {
	PatchAssets  []SophonPatchAssetProperty
	UnusedAssets []SophonUnusedAssetProperty
}
type SophonPatchAssetProperty struct {
	AssetName    string
	AssetSize    int64
	AssetHashMd5 string
	AssetInfos   []SophonPatchAssetInfo
}
type SophonPatchAssetInfo struct {
	VersionTag string
	Chunk      SophonPatchAssetChunk
}
type SophonPatchAssetChunk struct {
	PatchName, VersionTag, BuildId string
	PatchSize                      int64
	PatchMd5                       string
	PatchOffset, PatchLength       int64
	OriginalFileName               string
	OriginalFileLength             int64
	OriginalFileMd5                string
}
type SophonUnusedAssetProperty struct {
	VersionTag string
	AssetInfos []SophonUnusedAssetInfo
}
type SophonUnusedAssetInfo struct{ Assets []SophonUnusedAssetFile }
type SophonUnusedAssetFile struct {
	FileName string
	FileSize int64
	FileMd5  string
}

func signedWire(v uint64) (int64, error) {
	if v > 1<<63-1 {
		return 0, errors.New("Sophon 数值溢出")
	}
	return int64(v), nil
}
func parsePatchChunk(raw []byte) (SophonPatchAssetChunk, error) {
	var x SophonPatchAssetChunk
	e := visitWire(raw, func(n protowire.Number, t protowire.Type, b []byte, v uint64) error {
		if n == 1 || n == 2 || n == 3 || n == 5 || n == 8 || n == 10 {
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			switch n {
			case 1:
				x.PatchName = string(b)
			case 2:
				x.VersionTag = string(b)
			case 3:
				x.BuildId = string(b)
			case 5:
				x.PatchMd5 = string(b)
			case 8:
				x.OriginalFileName = string(b)
			case 10:
				x.OriginalFileMd5 = string(b)
			}
		} else if n == 4 || n == 6 || n == 7 || n == 9 {
			if e := wantType(t, protowire.VarintType); e != nil {
				return e
			}
			z, e := signedWire(v)
			if e != nil {
				return e
			}
			switch n {
			case 4:
				x.PatchSize = z
			case 6:
				x.PatchOffset = z
			case 7:
				x.PatchLength = z
			case 9:
				x.OriginalFileLength = z
			}
		}
		return nil
	})
	return x, e
}
func parsePatchProto(raw []byte) (SophonPatchProto, error) {
	var p SophonPatchProto
	e := visitWire(raw, func(n protowire.Number, t protowire.Type, b []byte, _ uint64) error {
		if e := wantType(t, protowire.BytesType); e != nil {
			return e
		}
		switch n {
		case 1:
			x, e := parsePatchAsset(b)
			if e != nil {
				return e
			}
			p.PatchAssets = append(p.PatchAssets, x)
		case 2:
			x, e := parseUnusedAsset(b)
			if e != nil {
				return e
			}
			p.UnusedAssets = append(p.UnusedAssets, x)
		}
		return nil
	})
	return p, e
}
func parsePatchAsset(raw []byte) (SophonPatchAssetProperty, error) {
	var x SophonPatchAssetProperty
	e := visitWire(raw, func(n protowire.Number, t protowire.Type, b []byte, v uint64) error {
		switch n {
		case 1, 3:
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			if n == 1 {
				x.AssetName = string(b)
			} else {
				x.AssetHashMd5 = string(b)
			}
		case 2:
			z, e := signedWire(v)
			if e != nil {
				return e
			}
			x.AssetSize = z
		case 4:
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			i, e := parsePatchInfo(b)
			if e != nil {
				return e
			}
			x.AssetInfos = append(x.AssetInfos, i)
		}
		return nil
	})
	return x, e
}
func parsePatchInfo(raw []byte) (SophonPatchAssetInfo, error) {
	var x SophonPatchAssetInfo
	e := visitWire(raw, func(n protowire.Number, t protowire.Type, b []byte, _ uint64) error {
		if n == 1 {
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			x.VersionTag = string(b)
		} else if n == 2 {
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			c, e := parsePatchChunk(b)
			if e != nil {
				return e
			}
			x.Chunk = c
		}
		return nil
	})
	return x, e
}
func parseUnusedAsset(raw []byte) (SophonUnusedAssetProperty, error) {
	var x SophonUnusedAssetProperty
	e := visitWire(raw, func(n protowire.Number, t protowire.Type, b []byte, _ uint64) error {
		if e := wantType(t, protowire.BytesType); e != nil {
			return e
		}
		if n == 1 {
			x.VersionTag = string(b)
		} else if n == 2 {
			var i SophonUnusedAssetInfo
			inner := visitWire(b, func(n protowire.Number, t protowire.Type, b []byte, _ uint64) error {
				if n != 1 {
					return nil
				}
				if e := wantType(t, protowire.BytesType); e != nil {
					return e
				}
				var f SophonUnusedAssetFile
				fe := visitWire(b, func(n protowire.Number, t protowire.Type, b []byte, v uint64) error {
					if n == 1 || n == 3 {
						if e := wantType(t, protowire.BytesType); e != nil {
							return e
						}
						if n == 1 {
							f.FileName = string(b)
						} else {
							f.FileMd5 = string(b)
						}
					} else if n == 2 {
						f.FileSize = int64(v)
					}
					return nil
				})
				if fe == nil {
					i.Assets = append(i.Assets, f)
				}
				return fe
			})
			if inner != nil {
				return inner
			}
			x.AssetInfos = append(x.AssetInfos, i)
		}
		return nil
	})
	return x, e
}

// visitWire rejects truncated fields and invalid wire types rather than accepting
// a partial manifest. Unknown fields are consumed for forwards compatibility.
func visitWire(b []byte, visit func(protowire.Number, protowire.Type, []byte, uint64) error) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return protowire.ParseError(n)
		}
		b = b[n:]
		var payload []byte
		var v uint64
		switch typ {
		case protowire.BytesType:
			payload, n = protowire.ConsumeBytes(b)
		case protowire.VarintType:
			v, n = protowire.ConsumeVarint(b)
		default:
			n = protowire.ConsumeFieldValue(num, typ, b)
		}
		if n < 0 {
			return protowire.ParseError(n)
		}
		if err := visit(num, typ, payload, v); err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}
func wantType(got, want protowire.Type) error {
	if got != want {
		return errors.New("Sophon protobuf 字段类型错误")
	}
	return nil
}
func parseChunk(b []byte) (chunk, error) {
	var c chunk
	err := visitWire(b, func(n protowire.Number, t protowire.Type, b []byte, v uint64) error {
		switch n {
		case 1, 2, 7:
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			switch n {
			case 1:
				c.ID = string(b)
			case 2:
				c.MD5 = string(b)
			case 7:
				c.CompressedMD5 = string(b)
			}
		case 3, 4, 5:
			if e := wantType(t, protowire.VarintType); e != nil {
				return e
			}
			if v > 1<<63-1 {
				return errors.New("Sophon 数值溢出")
			}
			switch n {
			case 3:
				c.Offset = int64(v)
			case 4:
				c.Compressed = int64(v)
			case 5:
				c.Size = int64(v)
			}
		}
		return nil
	})
	if err == nil && (!validMD5(c.MD5) || !validMD5(c.CompressedMD5) || c.Size <= 0 || c.Size > maxChunk || c.Compressed <= 0 || c.Compressed > maxChunk || c.ID == "") {
		err = errors.New("无效 Sophon chunk")
	}
	return c, err
}
func parseFile(b []byte, d downloadSpec) (gameFile, error) {
	var f gameFile
	err := visitWire(b, func(n protowire.Number, t protowire.Type, b []byte, v uint64) error {
		switch n {
		case 1, 2, 5:
			if e := wantType(t, protowire.BytesType); e != nil {
				return e
			}
			switch n {
			case 1:
				f.Name = string(b)
			case 5:
				f.MD5 = string(b)
			case 2:
				c, e := parseChunk(b)
				if e != nil {
					return e
				}
				c.Download = d
				f.Chunks = append(f.Chunks, c)
			}
		case 3, 4:
			if e := wantType(t, protowire.VarintType); e != nil {
				return e
			}
			if v > 1<<63-1 {
				return errors.New("Sophon 数值溢出")
			}
			if n == 3 {
				f.Folder = v != 0
			} else {
				f.Size = int64(v)
			}
		}
		return nil
	})
	if err != nil {
		return f, err
	}
	if f.Folder {
		return f, nil
	}
	if !validMD5(f.MD5) {
		return f, fmt.Errorf("无效文件 MD5: %s", f.Name)
	}
	offset := int64(0)
	for _, c := range f.Chunks {
		if c.Offset != offset || c.Size > f.Size-offset {
			return f, fmt.Errorf("Sophon 块不连续或越界: %s", f.Name)
		}
		offset += c.Size
	}
	if offset != f.Size {
		return f, fmt.Errorf("Sophon 文件大小不匹配: %s", f.Name)
	}
	return f, nil
}
func parseManifest(b []byte, d downloadSpec) ([]gameFile, error) {
	var files []gameFile
	err := visitWire(b, func(n protowire.Number, t protowire.Type, b []byte, _ uint64) error {
		if n != 1 {
			return nil
		}
		if e := wantType(t, protowire.BytesType); e != nil {
			return e
		}
		f, e := parseFile(b, d)
		if e != nil {
			return e
		}
		files = append(files, f)
		return nil
	})
	if err == nil && len(files) == 0 {
		err = errors.New("Sophon 清单为空")
	}
	return files, err
}
func validMD5(s string) bool { b, e := hex.DecodeString(s); return e == nil && len(b) == md5.Size }
func matches(b []byte, hash string) bool {
	sum := md5.Sum(b)
	return strings.EqualFold(hex.EncodeToString(sum[:]), hash)
}

// 每个下载协程在解压期间独占一个解码器。
var decoderPool sync.Pool

func decodeResource(b []byte, compression int, size int64, hash string) ([]byte, error) {
	if size < 0 || size > maxManifest {
		return nil, errors.New("资源解压大小超限")
	}
	if compression == 1 {
		// 池为空时按需创建，保留单线程解压和内存限制。
		dec, _ := decoderPool.Get().(*zstd.Decoder)
		var e error
		if dec == nil {
			dec, e = zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(maxManifest*2))
			if e != nil {
				return nil, e
			}
		}
		if e = dec.Reset(bytes.NewReader(b)); e != nil {
			dec.Close()
			return nil, e
		}
		b, e = io.ReadAll(io.LimitReader(dec, size+1))
		// 读取结束即释放输入引用，重置失败的解码器不再复用。
		if dec.Reset(nil) == nil {
			decoderPool.Put(dec)
		} else {
			dec.Close()
		}
		if e != nil {
			return nil, e
		}
	} else if compression != 0 {
		return nil, fmt.Errorf("不支持的压缩模式 %d", compression)
	}
	if int64(len(b)) != size || !matches(b, hash) {
		return nil, errors.New("资源大小或 MD5 校验失败")
	}
	return b, nil
}
func (a api) resource(ctx context.Context, address string, size int64) ([]byte, error) {
	if size < 0 || size > maxManifest {
		return nil, errors.New("下载大小超限")
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		b, e := a.resourceOnce(ctx, address, size)
		if e == nil {
			return b, nil
		}
		last = e
		if attempt < 2 {
			timer := time.NewTimer(time.Duration(attempt+1) * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil, last
}
func (a api) resourceOnce(ctx context.Context, address string, size int64) ([]byte, error) {
	req, e := newRequest(ctx, address)
	if e != nil {
		return nil, e
	}
	resp, e := a.client.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Sophon 下载 HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != size {
		return nil, errors.New("Sophon Content-Length 不匹配")
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, size+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) != size {
		return nil, errors.New("Sophon 下载长度不匹配")
	}
	return b, nil
}
func (a api) manifest(ctx context.Context, m manifestMeta) ([]gameFile, error) {
	address, e := m.Download.address(m.Manifest.ID)
	if e != nil {
		return nil, e
	}
	b, e := a.resource(ctx, address, int64(m.Manifest.Compressed))
	if e != nil {
		return nil, e
	}
	b, e = decodeResource(b, m.Download.Compression, int64(m.Manifest.Uncompressed), m.Manifest.Checksum)
	if e != nil {
		return nil, fmt.Errorf("清单 %s: %w", m.Matching, e)
	}
	return parseManifest(b, m.Chunks)
}
