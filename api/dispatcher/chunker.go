package dispatcher

import "github.com/JacobPotter/poke-db/api/tasks"

// ChunkMessages splits messages into groups no larger than size.
func ChunkMessages(messages []tasks.Message, size int) [][]tasks.Message {
	if size <= 0 {
		return nil
	}
	chunks := make([][]tasks.Message, 0, (len(messages)+size-1)/size)
	for start := 0; start < len(messages); start += size {
		end := min(start+size, len(messages))
		chunks = append(chunks, messages[start:end])
	}
	return chunks
}
