const RETRY_FREQUENCY_MILLISECONDS = 5_000

async function fetchMostViewedStream() {
    const response = await fetch("/api/stream")
    return await response.json()
}

function sleep(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
}

async function updateMostViewedStreamElements(stream) {
    const streamTitle = document.querySelector('#stream-title')
    streamTitle.textContent = stream.stream_title
    streamTitle.href = `https://kick.com/${stream.slug}`
    document.querySelector('#thumbnail').src = stream.thumbnail
    document.querySelector('#viewer-count').textContent = stream.viewer_count
    document.querySelector('#category').textContent = stream.category.name
}

async function main() {
    const stream = await fetchMostViewedStream()
    updateMostViewedStreamElements(stream)
}

(async () => {
    while (true) {
        await main()
        await sleep(RETRY_FREQUENCY_MILLISECONDS)
    }
})()