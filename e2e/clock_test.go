package e2e

import (
	"fmt"
	"testing"
	"time"
)

// clockScript は、setTimeout を advanceClock で早く進められるものに差し替える。進めなければ普段どおりに動く。
const clockScript = `(() => {
	const start = window.setTimeout.bind(window), stop = window.clearTimeout.bind(window);
	const pending = new Map();
	let skipped = 0;
	const now = () => performance.now() + skipped;
	window.setTimeout = (f, ms = 0, ...args) => {
		const timer = { due: now() + ms, run() { stop(id); pending.delete(id); f(...args); } };
		const id = start(() => timer.run(), ms);
		pending.set(id, timer);
		return id;
	};
	window.clearTimeout = (id) => { stop(id); pending.delete(id); };
	window.advanceClock = (ms) => {
		skipped += ms;
		const due = [...pending].filter(([, timer]) => timer.due <= now()).sort((a, b) => a[1].due - b[1].due);
		for (const [id, timer] of due) {
			if (pending.has(id)) timer.run();
		}
	};
})()`

// openPageWithClock は、advanceClock で時計を進められるタブで url を開く。
func openPageWithClock(t *testing.T, url string) *page {
	t.Helper()
	p := openPage(t, "about:blank")
	p.runBeforeLoad(clockScript)
	p.navigate(url)
	return p
}

// advanceClock は、画面の時計を d だけ進める。
func (p *page) advanceClock(d time.Duration) {
	p.t.Helper()
	eval[bool](p, fmt.Sprintf("(advanceClock(%d), true)", d.Milliseconds()))
}

// skewScript は、画面から見た時刻を skewClock でずらせるようにする。setTimeout はずれない。
// ブラウザの時計は最初から qry と 1 時間ずれている。
const skewScript = `(() => {
	const now = performance.now.bind(performance), wall = Date.now;
	let skew = 0;
	performance.now = () => now() + skew;
	Date.now = () => wall() + 3600000 + skew;
	window.skewClock = (ms) => { skew += ms; };
})()`

// openPageWithSkewableClock は、skewClock で時刻をずらせるタブで url を開く。
func openPageWithSkewableClock(t *testing.T, url string) *page {
	t.Helper()
	p := openPage(t, "about:blank")
	p.runBeforeLoad(skewScript)
	p.navigate(url)
	return p
}

// skewClock は、画面から見た時刻を d だけ先にずらす。
func (p *page) skewClock(d time.Duration) {
	p.t.Helper()
	eval[bool](p, fmt.Sprintf("(skewClock(%d), true)", d.Milliseconds()))
}
