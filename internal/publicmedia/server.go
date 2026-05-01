if directAudioURL, resolveErr := resolveDirectAudioURL(songURL); resolveErr == nil {
	if proxyURL, proxyErr := publicmedia.PublishProxy(directAudioURL); proxyErr == nil {
		statusMsg.Delete(bot, nil)
		sentMsg, sendErr := bot.SendAudio(chatID, gotgbot.InputFileByURL(proxyURL), opts)
		if sendErr == nil {
			if sentMsg != nil && sentMsg.Audio != nil && sentMsg.Audio.FileId != "" {
				storeMusicFileIDForAllKeys(songCacheKeys, sentMsg.Audio.FileId)
			}
			// ... rest of your existing success handling
			logger.L.Infof("Audio sent via proxy URL to chat %d", chatID)
			statistics.IncrementSongsDownloaded()
			return ext.EndGroups
		}
		logger.L.Warnf("Proxy URL send failed, falling back: %v", sendErr)
	}
}
