package app.sia.helper.session;

import android.os.Build;

import app.sia.helper.Ln;
import app.sia.helper.apps.AppCatalog;
import app.sia.helper.display.VirtualDisplaySession;
import app.sia.helper.encode.VideoEncoder;
import app.sia.helper.input.InputInjector;
import app.sia.helper.protocol.Frame;
import app.sia.helper.protocol.Messages;
import app.sia.helper.protocol.Protocol;
import app.sia.helper.protocol.ProtocolException;

import java.io.InputStream;
import java.io.OutputStream;
import java.net.Socket;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.LinkedBlockingDeque;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

import javax.net.ssl.SSLServerSocket;
import javax.net.ssl.SSLSocket;

public final class SessionServer {
    private final SSLServerSocket serverSocket;
    private final byte[] token;
    private final Map<Integer, VirtualDisplaySession> sessions = new LinkedHashMap<>();
    private final AtomicInteger nextSessionId = new AtomicInteger(1);

    private volatile boolean running = true;
    private volatile Client client;
    private Thread graceThread;

    public SessionServer(SSLServerSocket serverSocket, byte[] token) {
        this.serverSocket = serverSocket;
        this.token = token;
    }

    public int port() {
        return serverSocket.getLocalPort();
    }

    public void serve() {
        Ln.i("session TLS listening on " + serverSocket.getLocalPort());
        while (running) {
            try {
                Socket raw = serverSocket.accept();
                if (!(raw instanceof SSLSocket)) {
                    raw.close();
                    continue;
                }
                SSLSocket socket = (SSLSocket) raw;
                socket.setEnabledProtocols(new String[] {"TLSv1.3"});
                socket.startHandshake();
                handleClient(socket);
            } catch (Throwable t) {
                if (running) {
                    Ln.w("accept/handshake failed: " + t.getMessage());
                }
            }
        }
    }

    public void shutdown() {
        running = false;
        try {
            serverSocket.close();
        } catch (Exception ignored) {
        }
        closeAllSessions(Protocol.CLOSE_DISPLAY_REMOVED, "helper shutdown");
    }

    private void handleClient(SSLSocket socket) {
        Client incoming = new Client(socket);
        incoming.startWriter();
        try {
            Frame first = Frame.read(socket.getInputStream());
            if (first.type != Protocol.TYPE_HELLO || first.sessionId != 0) {
                socket.close();
                return;
            }
            Messages.Hello hello = Messages.parseHello(first.payload);
            if (!tokenEquals(hello.token, token)) {
                incoming.send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_TOKEN, "invalid token"));
                incoming.flushAndClose();
                return;
            }
            if (hello.protocolMax < Protocol.HELPER_PROTOCOL || hello.protocolMin > Protocol.HELPER_PROTOCOL) {
                incoming.send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_PROTOCOL, "protocol version"));
                incoming.flushAndClose();
                return;
            }
            Client previous = client;
            client = incoming;
            cancelGrace();
            if (previous != null) {
                previous.closeQuietly();
            }
            incoming.clientHevc = (hello.capabilityBits & Protocol.CAP_CLIENT_HEVC) != 0;
            incoming.send(Protocol.TYPE_HELLO_ACK, 0, 0, helloAck());
            resendLiveVideo();
            incoming.readLoop();
        } catch (Throwable t) {
            Ln.w("client session ended: " + t.getMessage());
        } finally {
            if (client == incoming) {
                client = null;
                startGrace();
            }
            incoming.closeQuietly();
        }
    }

    private byte[] helloAck() {
        int caps = 0;
        if (VideoEncoder.hasEncoder("video/hevc")) {
            caps |= Protocol.CAP_HELPER_HEVC;
        }
        if (Build.VERSION.SDK_INT >= 33) {
            caps |= Protocol.CAP_HELPER_TRUSTED_VD;
        }
        if (Build.VERSION.SDK_INT >= 31) {
            caps |= Protocol.CAP_HELPER_IME_HIDE;
        }
        List<Messages.SessionInfo> live = new ArrayList<>();
        synchronized (sessions) {
            for (VirtualDisplaySession s : sessions.values()) {
                live.add(s.info());
            }
        }
        return Messages.helloAck(Protocol.HELPER_PROTOCOL, Protocol.HELPER_VERSION, Build.VERSION.SDK_INT, caps, live);
    }

    private void resendLiveVideo() {
        synchronized (sessions) {
            for (VirtualDisplaySession s : sessions.values()) {
                s.requestKeyframe();
            }
        }
    }

    private void startGrace() {
        cancelGrace();
        graceThread = new Thread(() -> {
            try {
                Thread.sleep(30_000);
            } catch (InterruptedException e) {
                return;
            }
            if (client == null) {
                Ln.i("grace timeout, closing virtual displays");
                closeAllSessions(Protocol.CLOSE_GRACE, "reconnect grace expired");
            }
        }, "sia-grace");
        graceThread.start();
    }

    private void cancelGrace() {
        if (graceThread != null) {
            graceThread.interrupt();
            graceThread = null;
        }
    }

    private void closeAllSessions(int reason, String msg) {
        List<VirtualDisplaySession> copy;
        synchronized (sessions) {
            copy = new ArrayList<>(sessions.values());
            sessions.clear();
        }
        for (VirtualDisplaySession s : copy) {
            s.close(reason, msg);
        }
    }

    private void send(int type, int flags, int sessionId, byte[] payload) {
        Client c = client;
        if (c == null) {
            return;
        }
        try {
            c.send(type, flags, sessionId, payload);
        } catch (Throwable t) {
            Ln.w("send failed: " + t.getMessage());
        }
    }

    private static boolean tokenEquals(byte[] a, byte[] b) {
        if (a == null || b == null || a.length != b.length) {
            return false;
        }
        int diff = 0;
        for (int i = 0; i < a.length; i++) {
            diff |= a[i] ^ b[i];
        }
        return diff == 0;
    }

    private final class Client {
        final SSLSocket socket;
        final InputStream in;
        final OutputStream out;
        final AtomicInteger seq = new AtomicInteger(1);
        final LinkedBlockingDeque<Frame> controlOut = new LinkedBlockingDeque<>();
        final LinkedBlockingDeque<Frame> videoOut = new LinkedBlockingDeque<>();
        boolean clientHevc;
        volatile boolean writerRunning;
        Thread writer;

        Client(SSLSocket socket) {
            this.socket = socket;
            try {
                this.in = socket.getInputStream();
                this.out = socket.getOutputStream();
            } catch (Exception e) {
                throw new RuntimeException(e);
            }
        }

        void startWriter() {
            writerRunning = true;
            writer = new Thread(this::writeLoop, "sia-write");
            writer.start();
        }

        void writeLoop() {
            try {
                while (writerRunning) {
                    Frame frame = controlOut.poll();
                    if (frame == null) {
                        frame = videoOut.poll(200, TimeUnit.MILLISECONDS);
                    }
                    if (frame == null) {
                        continue;
                    }
                    frame.write(out);
                }
            } catch (Throwable t) {
                Ln.w("session write failed: " + t.getMessage());
                closeQuietly();
            }
        }

        void readLoop() throws Exception {
            while (running && client == this) {
                Frame frame = Frame.read(in);
                dispatch(frame);
            }
        }

        void dispatch(Frame frame) throws Exception {
            switch (frame.type) {
                case Protocol.TYPE_PING:
                    send(Protocol.TYPE_PONG, 0, 0, frame.payload);
                    break;
                case Protocol.TYPE_PONG:
                    break;
                case Protocol.TYPE_LIST_APPS:
                    try {
                        send(Protocol.TYPE_APP_LIST, 0, 0, Messages.appList(AppCatalog.listLaunchable()));
                    } catch (Throwable t) {
                        Ln.w("LIST_APPS failed: " + t.getMessage());
                        send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_INTERNAL, String.valueOf(t.getMessage())));
                    }
                    break;
                case Protocol.TYPE_GET_APP_ICON:
                    try {
                        String pkg = Messages.parseGetAppIcon(frame.payload);
                        send(Protocol.TYPE_APP_ICON, 0, 0, Messages.appIcon(pkg, AppCatalog.iconPng(pkg)));
                    } catch (Throwable t) {
                        Ln.w("GET_APP_ICON failed: " + t.getMessage());
                        send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_INTERNAL, String.valueOf(t.getMessage())));
                    }
                    break;
                case Protocol.TYPE_OPEN_SESSION:
                    openSession(frame);
                    break;
                case Protocol.TYPE_CLOSE_SESSION:
                    closeSession(frame.sessionId, Protocol.CLOSE_CLIENT, "client close");
                    break;
                case Protocol.TYPE_REQUEST_KEYFRAME:
                    withSession(frame.sessionId, VirtualDisplaySession::requestKeyframe);
                    break;
                case Protocol.TYPE_INPUT_TOUCH:
                    injectTouch(frame);
                    break;
                case Protocol.TYPE_INPUT_KEY:
                    injectKey(frame);
                    break;
                case Protocol.TYPE_GOODBYE:
                    closeQuietly();
                    break;
                default:
                    if ((frame.flags & Protocol.FLAG_IGNORE_UNKNOWN) == 0) {
                        send(Protocol.TYPE_ERROR, 0, frame.sessionId, Messages.error(Protocol.ERR_INTERNAL, "unsupported type " + frame.type));
                    }
                    break;
            }
        }

        void openSession(Frame frame) throws Exception {
            try {
                Messages.OpenSession req = Messages.parseOpenSession(frame.payload);
                if (req.width != 0 && (req.width < 160 || req.height < 160)) {
                    send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_BAD_SIZE, "size too small"));
                    return;
                }
                synchronized (sessions) {
                    if (sessions.size() >= Protocol.MAX_SESSIONS) {
                        send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_SESSION_LIMIT, "session limit"));
                        return;
                    }
                }
                int id = nextSessionId.getAndIncrement();
                VirtualDisplaySession session = new VirtualDisplaySession(id, req, clientHevc, SessionServer.this::send);
                try {
                    session.open();
                } catch (Throwable t) {
                    Ln.e("OPEN_SESSION failed", t);
                    int code = t.getMessage() != null && t.getMessage().contains("launcher")
                            ? Protocol.ERR_START_APP
                            : Protocol.ERR_VD_FAILED;
                    session.close(Protocol.CLOSE_DISPLAY_REMOVED, t.getMessage());
                    send(Protocol.TYPE_ERROR, 0, 0, Messages.error(code, String.valueOf(t.getMessage())));
                    return;
                }
                synchronized (sessions) {
                    sessions.put(id, session);
                }
                send(
                        Protocol.TYPE_SESSION_OPENED,
                        0,
                        id,
                        Messages.sessionOpened(session.displayId, session.width, session.height, session.dpi));
                session.requestKeyframe();
            } catch (ProtocolException e) {
                send(Protocol.TYPE_ERROR, 0, 0, Messages.error(Protocol.ERR_INTERNAL, e.getMessage()));
            }
        }

        void closeSession(int sessionId, int reason, String msg) throws Exception {
            VirtualDisplaySession session;
            synchronized (sessions) {
                session = sessions.remove(sessionId);
            }
            if (session == null) {
                send(Protocol.TYPE_ERROR, 0, sessionId, Messages.error(Protocol.ERR_UNKNOWN_SESSION, "unknown session"));
                return;
            }
            session.close(reason, msg);
        }

        void injectTouch(Frame frame) throws Exception {
            VirtualDisplaySession session = session(frame.sessionId);
            if (session == null) {
                send(Protocol.TYPE_ERROR, 0, frame.sessionId, Messages.error(Protocol.ERR_UNKNOWN_SESSION, "unknown session"));
                return;
            }
            try {
                InputInjector.touch(session.displayId, session.width, session.height, frame.payload);
            } catch (Throwable t) {
                InputInjector.logFailure(t);
                send(Protocol.TYPE_ERROR, 0, frame.sessionId, Messages.error(Protocol.ERR_INJECT, String.valueOf(t.getMessage())));
            }
        }

        void injectKey(Frame frame) throws Exception {
            VirtualDisplaySession session = session(frame.sessionId);
            if (session == null) {
                send(Protocol.TYPE_ERROR, 0, frame.sessionId, Messages.error(Protocol.ERR_UNKNOWN_SESSION, "unknown session"));
                return;
            }
            try {
                InputInjector.key(session.displayId, frame.payload);
            } catch (Throwable t) {
                InputInjector.logFailure(t);
                send(Protocol.TYPE_ERROR, 0, frame.sessionId, Messages.error(Protocol.ERR_INJECT, String.valueOf(t.getMessage())));
            }
        }

        void withSession(int sessionId, SessionAction action) {
            VirtualDisplaySession session = session(sessionId);
            if (session != null) {
                action.run(session);
            }
        }

        VirtualDisplaySession session(int id) {
            synchronized (sessions) {
                return sessions.get(id);
            }
        }

        void send(int type, int flags, int sessionId, byte[] payload) throws Exception {
            Frame frame = new Frame(type, flags, sessionId, seq.getAndIncrement(), payload);
            if (type == Protocol.TYPE_VIDEO_FRAME && (flags & Protocol.FLAG_END) == 0) {
                dropBackloggedVideo();
            }
            if (type == Protocol.TYPE_VIDEO_FRAME || type == Protocol.TYPE_VIDEO_CONFIG) {
                videoOut.offerLast(frame);
            } else {
                controlOut.offerLast(frame);
            }
        }

        void dropBackloggedVideo() {
            int pendingVideo = 0;
            for (Frame queued : videoOut) {
                if (queued.type == Protocol.TYPE_VIDEO_FRAME && (queued.flags & Protocol.FLAG_END) == 0) {
                    pendingVideo++;
                }
            }
            if (pendingVideo < 2) {
                return;
            }
            Iterator<Frame> it = videoOut.iterator();
            while (it.hasNext()) {
                Frame queued = it.next();
                if (queued.type == Protocol.TYPE_VIDEO_FRAME
                        && (queued.flags & Protocol.FLAG_KEYFRAME) == 0
                        && (queued.flags & Protocol.FLAG_END) == 0) {
                    it.remove();
                    break;
                }
            }
        }

        void flushAndClose() {
            long deadline = System.currentTimeMillis() + 500;
            while (System.currentTimeMillis() < deadline
                    && (!controlOut.isEmpty() || !videoOut.isEmpty())) {
                try {
                    Thread.sleep(20);
                } catch (InterruptedException e) {
                    break;
                }
            }
            closeQuietly();
        }

        void closeQuietly() {
            writerRunning = false;
            if (writer != null) {
                writer.interrupt();
            }
            try {
                socket.close();
            } catch (Exception ignored) {
            }
        }
    }

    private interface SessionAction {
        void run(VirtualDisplaySession session);
    }
}
