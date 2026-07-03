package rag

// splitter 是纯函数固定字符分段器(阶段1 决策:800 字符 + 100 重叠,§2.3 不做父子/问答分段)。
// 不引入 langchain;中英混合按 rune 切(避免半截 UTF-8)。

// 分段默认参数(阶段1 用户确认)。
const (
	defaultChunkSize = 800
	defaultOverlap   = 100
)

// Split 把文本按固定字符大小 + 重叠切成块。
// chunkSize 是每块最大 rune 数;overlap 是相邻块重叠 rune 数(必须 < chunkSize)。
// 空文本返回 nil。文本短于 chunkSize 时返回单块。
//
// 算法:步长 = chunkSize - overlap,从 0 起每次取 [i, i+chunkSize),直到末尾。
// 最后一块若恰好等于前一块(剩余 < 步长),跳过避免重复。
func Split(text string, chunkSize, overlap int) []string {
	if len(text) == 0 {
		return nil
	}
	if chunkSize <= 0 {
		chunkSize = defaultChunkSize
	}
	if overlap < 0 || overlap >= chunkSize {
		overlap = defaultOverlap
		if overlap >= chunkSize {
			overlap = chunkSize / 4
		}
	}

	runes := []rune(text)
	n := len(runes)
	if n <= chunkSize {
		return []string{string(runes)}
	}

	step := chunkSize - overlap
	var chunks []string
	for i := 0; i < n; i += step {
		end := i + chunkSize
		if end > n {
			end = n
		}
		chunks = append(chunks, string(runes[i:end]))
		if end == n {
			break
		}
	}
	return chunks
}
