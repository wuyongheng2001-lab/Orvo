# Patch noVNC's keyboard target and serialize clipboard transfers.
# The resulting rfb.js retains noVNC's MPL-2.0 license header.
from pathlib import Path
import sys

root = Path(sys.argv[1]) if len(sys.argv) > 1 else Path('/usr/share/novnc')
path = root / 'core/rfb.js'
source = path.read_text()
original = path.with_name('rfb.orvo-original.js')
if 'orvoPasteText(text)' in source:
    if not original.exists():
        raise SystemExit('Restore the package rfb.js before applying a new clipboard patch')
    source = original.read_text()
else:
    original.write_text(source)
ui = root / 'app/ui.js'
u = ui.read_text() if ui.exists() else ''
u = u.replace('orvo=2', 'orvo=3')
u = u.replace('"../core/rfb.js"', '"../core/rfb.js?orvo=3"')
page = root / 'vnc.html'
h = (page.read_text() if page.exists() else '').replace('orvo=2', 'orvo=3').replace('"./app/ui.js"', '"./app/ui.js?orvo=3"')
h = h.replace('src="orvo-clipboard.js"', 'src="orvo-clipboard.js?orvo=3"')

def replace_once(old, new):
    global source
    if source.count(old) != 1:
        raise SystemExit('Unsupported noVNC version: Orvo input/clipboard patch did not apply')
    source = source.replace(old, new)

# Keep noVNC's key tracking and focus lifecycle when the workbench supplies an
# editable host target for IME. Legacy viewers continue to use the canvas.
replace_once('''    focus(options) {
        this._canvas.focus(options);
    }

    blur() {
        this._canvas.blur();
    }''', '''    orvoSetKeyboardTarget(target) {
        this._keyboard.ungrab();
        this._orvoKeyboardTarget = target || this._canvas;
        this._keyboard = new Keyboard(this._orvoKeyboardTarget);
        this._keyboard.onkeyevent = this._handleKeyEvent.bind(this);
        if (this._rfbConnectionState === 'connected' && !this._viewOnly) {
            this._keyboard.grab();
        }
    }

    focus(options) {
        (this._orvoKeyboardTarget || this._canvas).focus(options);
    }

    blur() {
        (this._orvoKeyboardTarget || this._canvas).blur();
    }''')

replace_once('    clipboardPasteFrom(text) {', '''    // Orvo: serialize the clipboard notification, data transfer and paste.
    // A server fence confirms it has processed the provided clipboard data.
    _orvoQueueInput(action) {
        const generation = this._orvoInputGeneration;
        const result = (this._orvoInputChain || Promise.resolve()).then(() => {
            if (generation !== this._orvoInputGeneration) throw new Error('Input target changed');
            return action();
        });
        this._orvoInputChain = result;
        const clear = () => {
            if (this._orvoInputChain === result) this._orvoInputChain = null;
        };
        // A failed text transfer also cancels keys/clicks already queued behind
        // it, so an Enter cannot submit a form with the committed text missing.
        result.then(clear, clear);
        return result;
    }

    orvoSetInputActive(active) {
        this._orvoWireKeys ||= new Map();
        if (this._viewOnly === !active) return;
        if (!active) {
            this._orvoInputGeneration = (this._orvoInputGeneration || 0) + 1;
            this._orvoInputChain = null;
            for (const pending of [this._orvoInputFence, this._orvoPasteJob]) {
                if (!pending) continue;
                clearTimeout(pending.timer);
                pending.reject(new Error('Input target changed'));
            }
            this._orvoInputFence = this._orvoPasteJob = null;
            for (const [code, keysym] of this._orvoWireKeys.values()) this._orvoSendKey(keysym, code, false);
            this._orvoWireKeys.clear();
            if (this._orvoMouseDown) this._orvoSendMouse(...this._orvoMouseDown, 0);
            this._mouseButtonMask = 0;
            clearTimeout(this._mouseMoveTimer);
            this._mouseMoveTimer = null;
        }
        this.viewOnly = !active;
    }

    orvoRunInput(action) {
        return this._orvoQueueInput(() => this._orvoRunInput(action));
    }

    async _orvoRunInput(action) {
        if (this._rfbConnectionState !== 'connected' || this._viewOnly || !this._supportsFence)
            throw new Error('Input transport is not ready');
        // Flush preceding VNC clicks/keys before a browser text insertion.
        const generation = this._orvoInputGeneration;
        await new Promise((resolve, reject) => {
            const id = 'orvo-input-' + (this._orvoInputSequence = (this._orvoInputSequence || 0) + 1);
            const timer = setTimeout(() => {
                this._orvoInputFence = null;
                reject(new Error('Input fence timed out'));
            }, 4000);
            this._orvoInputFence = { id, timer, resolve, reject };
            RFB.messages.clientFence(this._sock, (1 << 31) | 1, id);
        });
        const ensureTarget = () => {
            if (this._rfbConnectionState !== 'connected') throw new Error('Input disconnected');
            if (generation !== this._orvoInputGeneration) throw new Error('Input target changed');
        };
        ensureTarget();
        // These operations keep the current queue position. Queuing a new
        // paste from inside the action would wait for the action itself.
        return action((...key) => { ensureTarget(); return this._orvoSendKey(...key); },
                      text => { ensureTarget(); return this._orvoPasteText(text); });
    }

    orvoPasteContent(content, pasteImage, valid, pasteText) {
        // Reserve the queue before asynchronous host clipboard/image decoding.
        // Keep a rejection handler attached even if an earlier input fails.
        const pending = Promise.resolve(content).then(value => ({value}), error => ({error}));
        return this._orvoQueueInput(async () => {
            const {value, error} = await pending;
            if (error) throw error;
            if (!valid()) throw new Error('Input target changed');
            if (value.png || value.files || value.fileSelection) return this._orvoRunInput(() => pasteImage(value));
            if (pasteText) return this._orvoRunInput(() => pasteText(value.text || ''));
            return this._orvoPasteText(value.text || '');
        });
    }

    orvoPasteText(text) {
        return this._orvoQueueInput(() => this._orvoPasteText(text));
    }

    _orvoPasteText(text) {
        return new Promise((resolve, reject) => {
            if (this._rfbConnectionState !== 'connected' || this._viewOnly ||
                !this._supportsFence ||
                !this._clipboardServerCapabilitiesActions[extendedClipboardActionNotify] ||
                !this._clipboardServerCapabilitiesActions[extendedClipboardActionProvide]) {
                reject(new Error('Clipboard transport is not ready'));
                return;
            }
            const id = 'orvo-paste-' + (this._orvoPasteSequence = (this._orvoPasteSequence || 0) + 1);
            // Reaching the timeout means no X client ever received the data
            // (or the connection stalled), so the text is not in the guest and
            // queued input behind it is dropped rather than sent without it.
            const timer = setTimeout(() => {
                if (this._orvoPasteJob?.id === id) this._orvoPasteJob = null;
                reject(new Error('Remote application did not accept the paste'));
            }, 4000);
            // Xvnc asks for the data only when an X client reads the clipboard,
            // which is usually the application handling the paste. Once the
            // server has the announcement, paste; the request that follows is
            // answered with this text by noVNC. A guest clipboard watcher may
            // read first: Xvnc then keeps the data and serves the paste itself
            // without asking again, so a provide before Ctrl+V is remembered.
            this._orvoPasteJob = {id, timer, resolve, reject, phase: 'announce', provided: false};
            this.clipboardPasteFrom(text);
            RFB.messages.clientFence(this._sock, (1 << 31) | 1, id);
        });
    }

    _orvoPasteKeys() {
        // Punctuation can commit while Shift is still physically held.
        // Paste with a plain Ctrl+V, then restore the wire modifiers;
        // queued host key releases will follow in their normal order.
        const modifiers = [...(this._orvoModifiers || [])];
        for (const [code, sym] of modifiers) this._orvoSendKey(sym, code, false);
        this._orvoSendKey(0xffe3, 'ControlLeft', true);
        this._orvoSendKey(0x76, 'KeyV', true);
        this._orvoSendKey(0x76, 'KeyV', false);
        this._orvoSendKey(0xffe3, 'ControlLeft', false);
        for (const [code, sym] of modifiers) this._orvoSendKey(sym, code, true);
    }

    clipboardPasteFrom(text) {''')

replace_once('''    sendKey(keysym, code, down) {
        if (this._rfbConnectionState''', '''    sendKey(keysym, code, down) {
        if (this._orvoInputChain) {
            this._orvoQueueInput(() => this._orvoSendKey(keysym, code, down));
            return;
        }
        this._orvoSendKey(keysym, code, down);
    }

    _orvoSendKey(keysym, code, down) {
        if (this._rfbConnectionState''')
replace_once('''            this.sendKey(keysym, code, true);
            this.sendKey(keysym, code, false);''', '''            this._orvoSendKey(keysym, code, true);
            this._orvoSendKey(keysym, code, false);''')
replace_once('''        const scancode = XtScancode[code];''', '''        // Track modifiers when they actually reach the wire, including keys
        // waiting behind text transfers. Host key state may already be newer.
        if (keysym >= 0xffe1 && keysym <= 0xffee) {
            this._orvoModifiers ||= new Map();
            if (down) this._orvoModifiers.set(code, keysym);
            else this._orvoModifiers.delete(code);
        }
        if (this._orvoWireKeys) {
            const key = code || keysym;
            if (down) this._orvoWireKeys.set(key, [code, keysym]);
            else this._orvoWireKeys.delete(key);
        }
        const scancode = XtScancode[code];''')
# WebKit on macOS fills MouseEvent.buttons from the hardware state when it
# handles the event ([NSEvent pressedMouseButtons]), not from the event: a
# quick tap or a synthesized click reads 0 on mousedown, and a release handled
# late can still read the button as held. noVNC would then send no press, or
# no release. The event's own button is reliable, so apply that transition.
replace_once('''        let bmask = RFB._convertButtonMask(ev.buttons);

        let down = ev.type == 'mousedown';''', '''        let bmask = RFB._convertButtonMask(ev.buttons);
        const orvoButton = [1, 4, 2, 8, 16][ev.button];
        if (orvoButton && ev.type === 'mousedown') {
            bmask |= RFB._convertButtonMask(orvoButton);
        } else if (orvoButton && ev.type === 'mouseup') {
            bmask &= ~RFB._convertButtonMask(orvoButton);
        }

        let down = ev.type == 'mousedown';''')
replace_once('''    _sendMouse(x, y, mask) {''', '''    _sendMouse(x, y, mask) {
        if (this._orvoInputChain) {
            this._orvoQueueInput(() => this._orvoSendMouse(x, y, mask));
            return;
        }
        this._orvoSendMouse(x, y, mask);
    }

    _orvoSendMouse(x, y, mask) {''')
replace_once('''        // Highest bit in mask is never sent to the server''', '''        if (this._orvoWireKeys) this._orvoMouseDown = mask ? [x, y] : null;

        // Highest bit in mask is never sent to the server''')
provide = 'RFB.messages.extendedClipboardProvide(this._sock, [extendedClipboardFormatText], [this._clipboardText]);'
replace_once(provide, provide + '''
                        const orvoPaste = this._orvoPasteJob;
                        if (orvoPaste?.phase === 'announce') {
                            orvoPaste.provided = true;
                        } else if (orvoPaste?.phase === 'pasted') {
                            // The application read the paste: confirm the
                            // server has the data before later input follows.
                            orvoPaste.phase = 'keys';
                            RFB.messages.clientFence(this._sock, (1 << 31) | 1, orvoPaste.id + '-keys');
                        }''')
replace_once('''        if (!(flags & (1<<31))) {
            return this._fail("Unexpected fence response");
        }''', '''        if (!(flags & (1<<31))) {
            const input = this._orvoInputFence;
            if (input && payload === input.id) {
                clearTimeout(input.timer);
                this._orvoInputFence = null;
                input.resolve();
                return true;
            }
            if (payload.startsWith('orvo-input-')) return true;
            const job = this._orvoPasteJob;
            if (job && job.phase === 'announce' && payload === job.id) {
                this._orvoPasteKeys();
                if (job.provided) {
                    // The server already holds the data and answers the
                    // application's read itself: confirm the keys arrived.
                    job.phase = 'keys';
                    RFB.messages.clientFence(this._sock, (1 << 31) | 1, job.id + '-keys');
                } else {
                    job.phase = 'pasted';
                }
                return true;
            }
            if (job && job.phase === 'keys' && payload === job.id + '-keys') {
                clearTimeout(job.timer);
                // An application may still be inserting the data it received.
                // Replacing the clipboard at once can lose that paste, so a
                // following text transfer waits briefly.
                job.phase = 'settle';
                job.timer = setTimeout(() => {
                    if (this._orvoPasteJob === job) this._orvoPasteJob = null;
                    job.resolve();
                }, 150);
                return true;
            }
            // A late acknowledgement after a timeout must not disconnect.
            if (payload.startsWith('orvo-paste-')) return true;
            return this._fail("Unexpected fence response");
        }''')
path.write_text(source)
if ui.exists(): ui.write_text(u)
if page.exists(): page.write_text(h)
