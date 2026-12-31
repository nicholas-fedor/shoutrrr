package googlechat

// JSON is the actual payload being sent to the Google Chat API.
type JSON struct {
	// Thread is the thread the message goes to. An empty one starts a new thread.
	Thread thread `json:"thread,omitzero"`
	// Text is the message.
	Text string `json:"text"`
}

// thread names the thread of a message.
type thread struct {
	// ThreadKey is the sender's own name for the thread.
	ThreadKey string `json:"threadKey"`
}

// errorReply is the JSON that Google Chat answers a refused request with.
type errorReply struct {
	// Error describes the refusal.
	Error struct {
		// Message says what is wrong with the request.
		Message string `json:"message"`
	} `json:"error"`
}
