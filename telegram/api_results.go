package telegram

import "github.com/IMXD20/gaespagram/schema"

// MessageSummary is a small read-only view of a message's common fields.
type MessageSummary struct {
	ID       int32
	Date     int32
	Text     string
	Outgoing bool
	Service  bool
}

// SummarizeMessages extracts common message fields while preserving raw TL
// results for callers that need media, entities, reactions or pagination data.
func SummarizeMessages(result schema.TMessagesMessages) []MessageSummary {
	var messages []schema.TMessage
	switch page := result.(type) {
	case *schema.CMessagesMessages:
		if page == nil {
			return nil
		}
		messages = page.Messages
	case *schema.CMessagesMessagesSlice:
		if page == nil {
			return nil
		}
		messages = page.Messages
	case *schema.CMessagesChannelMessages:
		if page == nil {
			return nil
		}
		messages = page.Messages
	default:
		return nil
	}
	out := make([]MessageSummary, 0, len(messages))
	for _, item := range messages {
		switch message := item.(type) {
		case *schema.CMessage:
			if message == nil {
				continue
			}
			out = append(out, MessageSummary{ID: message.Id, Date: message.Date, Text: message.Message, Outgoing: message.Out})
		case *schema.CMessageService:
			if message == nil {
				continue
			}
			out = append(out, MessageSummary{ID: message.Id, Date: message.Date, Outgoing: message.Out, Service: true})
		}
	}
	return out
}

// GetHistorySummaries returns plain message IDs, dates, text and direction.
func (a *Client) GetHistorySummaries(from any, options HistoryOptions) ([]MessageSummary, error) {
	page, err := a.GetHistory(from, options)
	if err != nil {
		return nil, err
	}
	return summarizeItems(page.Items), nil
}

// SearchMessageSummaries returns a plain view of one message search page.
func (a *Client) SearchMessageSummaries(from any, query string, limit ...int32) ([]MessageSummary, error) {
	page, err := a.SearchMessages(from, query, limit...)
	if err != nil {
		return nil, err
	}
	return summarizeItems(page.Items), nil
}

func summarizeItems(messages []Message) []MessageSummary {
	out := make([]MessageSummary, len(messages))
	for i, message := range messages {
		out[i] = MessageSummary{ID: message.ID, Date: message.Date, Text: message.Text, Outgoing: message.Outgoing, Service: message.Service}
	}
	return out
}
