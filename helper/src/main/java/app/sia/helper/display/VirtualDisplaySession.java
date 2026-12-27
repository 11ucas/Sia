package app.sia.helper.display;

import android.app.ActivityOptions;
import android.content.Context;
import android.content.Intent;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.view.Display;
import android.view.Surface;

import app.sia.helper.FakeContext;
import app.sia.helper.Ln;
import app.sia.helper.apps.ActivityStarter;
import app.sia.helper.apps.AppCatalog;
import app.sia.helper.encode.VideoEncoder;
import app.sia.helper.protocol.Messages;
import app.sia.helper.protocol.Protocol;

import java.lang.reflect.Constructor;
import java.lang.reflect.Method;

public final class VirtualDisplaySession {
    public interface Events {
        void send(int type, int flags, int sessionId, byte[] payload);
    }

    private static final int FLAG_PUBLIC = DisplayManager.VIRTUAL_DISPLAY_FLAG_PUBLIC;
    private static final int FLAG_PRESENTATION = DisplayManager.VIRTUAL_DISPLAY_FLAG_PRESENTATION;
    private static final int FLAG_OWN_CONTENT_ONLY = DisplayManager.VIRTUAL_DISPLAY_FLAG_OWN_CONTENT_ONLY;
    private static final int FLAG_SUPPORTS_TOUCH = 1 << 6;
    private static final int FLAG_ROTATES_WITH_CONTENT = 1 << 7;
    private static final int FLAG_DESTROY_CONTENT_ON_REMOVAL = 1 << 8;
    private static final int FLAG_SHOULD_SHOW_SYSTEM_DECORATIONS = 1 << 9;
    private static final int FLAG_TRUSTED = 1 << 10;
    private static final int FLAG_OWN_DISPLAY_GROUP = 1 << 11;
    private static final int FLAG_ALWAYS_UNLOCKED = 1 << 12;
    private static final int FLAG_TOUCH_FEEDBACK_DISABLED = 1 << 13;
    private static final int FLAG_OWN_FOCUS = 1 << 14;
    private static final int FLAG_DEVICE_DISPLAY_GROUP = 1 << 15;

    public final int sessionId;
    public final String packageName;
    public final boolean moveToDefaultOnClose;
    public int displayId = -1;
    public int width;
    public int height;
    public int dpi;
    public boolean trusted;

    private final Events events;
    private final Handler mainHandler;
    private VirtualDisplay virtualDisplay;
    private VideoEncoder encoder;
    private volatile boolean closed;
    private volatile boolean taskMovedSent;
    private Thread watcher;
    private Thread keepActive;

    public VirtualDisplaySession(
            int sessionId,
            Messages.OpenSession req,
            boolean clientHevc,
            Events events) {
        this.sessionId = sessionId;
        this.packageName = req.packageName;
        this.moveToDefaultOnClose = (req.flags & Protocol.OPEN_MOVE_TO_DEFAULT) != 0;
        this.width = even(req.width > 0 ? req.width : Protocol.DEFAULT_WIDTH);
        this.height = even(req.height > 0 ? req.height : Protocol.DEFAULT_HEIGHT);
        this.dpi = req.dpi > 0 ? req.dpi : Protocol.DEFAULT_DPI;
        matchPhoneOrientation();
        this.events = events;
        this.mainHandler = new Handler(Looper.getMainLooper());
        this.req = req;
        this.clientHevc = clientHevc;
    }

    private final Messages.OpenSession req;
    private final boolean clientHevc;

    public void open() throws Exception {
        int bitrate = req.videoBitrate > 0 ? req.videoBitrate : Protocol.DEFAULT_BITRATE;
        int maxFps = req.maxFps > 0 ? req.maxFps : 60;
        encoder = new VideoEncoder(req.codecPref, clientHevc, width, height, dpi, bitrate, maxFps, encoderCallback(bitrate));
        Surface surface = encoder.start();
        virtualDisplay = createDisplay(surface, req);
        displayId = virtualDisplay.getDisplay().getDisplayId();
        Display display = virtualDisplay.getDisplay();
        if (display != null) {
            android.util.DisplayMetrics metrics = new android.util.DisplayMetrics();
            display.getRealMetrics(metrics);
            if (metrics.widthPixels > 0) {
                width = metrics.widthPixels;
                height = metrics.heightPixels;
                dpi = metrics.densityDpi;
            }
        }
        applyImePolicy(req.imePolicy);
        boolean startApp = (req.flags & Protocol.OPEN_START_APP) != 0 || (req.packageName != null && !req.packageName.isEmpty());
        if (startApp) {
            startAppOnDisplay();
        }
        startWatcher();
        startKeepActive();
        Ln.i("session " + sessionId + " displayId=" + displayId + " " + width + "x" + height + "/" + dpi + " trusted=" + trusted);
    }

    public void requestKeyframe() {
        if (encoder != null) {
            encoder.requestKeyframe();
        }
    }

    public void close(int reason, String msg) {
        if (closed) {
            return;
        }
        closed = true;
        if (watcher != null) {
            watcher.interrupt();
        }
        if (keepActive != null) {
            keepActive.interrupt();
        }
        events.send(Protocol.TYPE_VIDEO_FRAME, Protocol.FLAG_END, sessionId, new byte[0]);
        if (moveToDefaultOnClose && packageName != null && !packageName.isEmpty()) {
            try {
                startPackageOnDisplay(0);
            } catch (Throwable t) {
                Ln.w("move to default display failed: " + t.getMessage());
            }
        }
        if (virtualDisplay != null) {
            virtualDisplay.release();
            virtualDisplay = null;
        }
        if (encoder != null) {
            encoder.stop();
            encoder = null;
        }
        events.send(Protocol.TYPE_SESSION_CLOSED, 0, sessionId, Messages.sessionClosed(reason, msg));
        Ln.i("session " + sessionId + " closed: " + msg);
    }

    public Messages.SessionInfo info() {
        Messages.SessionInfo s = new Messages.SessionInfo();
        s.sessionId = sessionId;
        s.displayId = displayId;
        s.width = width;
        s.height = height;
        s.dpi = dpi;
        s.packageName = packageName;
        return s;
    }

    private VirtualDisplay createDisplay(Surface surface, Messages.OpenSession req) throws Exception {
        int flags = baseFlags(req, true);
        try {
            VirtualDisplay vd = newDisplayManager().createVirtualDisplay("sia-" + sessionId, width, height, dpi, surface, flags);
            if (vd == null) {
                throw new IllegalStateException("createVirtualDisplay returned null");
            }
            trusted = Build.VERSION.SDK_INT >= 33;
            return vd;
        } catch (Throwable first) {
            Ln.w("trusted virtual display failed, retrying without TRUSTED: " + first.getMessage());
            int fallback = baseFlags(req, false);
            VirtualDisplay vd = newDisplayManager().createVirtualDisplay("sia-" + sessionId, width, height, dpi, surface, fallback);
            if (vd == null) {
                throw new IllegalStateException("createVirtualDisplay failed: " + first.getMessage());
            }
            trusted = false;
            return vd;
        }
    }

    private int baseFlags(Messages.OpenSession req, boolean trustedFlags) {
        int flags = FLAG_PUBLIC
                | FLAG_PRESENTATION
                | FLAG_OWN_CONTENT_ONLY
                | FLAG_SUPPORTS_TOUCH
                | FLAG_ROTATES_WITH_CONTENT;
        if ((req.flags & Protocol.OPEN_SYSTEM_DECOR) != 0) {
            flags |= FLAG_SHOULD_SHOW_SYSTEM_DECORATIONS;
        }
        if (!moveToDefaultOnClose) {
            flags |= FLAG_DESTROY_CONTENT_ON_REMOVAL;
        }
        if (trustedFlags && Build.VERSION.SDK_INT >= 33) {
            flags |= FLAG_TRUSTED | FLAG_OWN_DISPLAY_GROUP | FLAG_ALWAYS_UNLOCKED | FLAG_TOUCH_FEEDBACK_DISABLED;
            if (Build.VERSION.SDK_INT >= 34) {
                flags |= FLAG_OWN_FOCUS | FLAG_DEVICE_DISPLAY_GROUP;
            }
        }
        return flags;
    }

    private DisplayManager newDisplayManager() throws Exception {
        try {
            Constructor<DisplayManager> ctor = DisplayManager.class.getDeclaredConstructor(Context.class);
            ctor.setAccessible(true);
            return ctor.newInstance(FakeContext.get());
        } catch (Throwable t) {
            return (DisplayManager) FakeContext.get().getSystemService(Context.DISPLAY_SERVICE);
        }
    }

    private void startAppOnDisplay() throws Exception {
        startPackageOnDisplay(displayId);
        Integer current = waitForPackageDisplay(packageName, 2500);
        if (current != null && current != displayId) {
            emitTaskMoved(current);
        }
    }

    private void startPackageOnDisplay(int targetDisplayId) throws Exception {
        Intent intent = AppCatalog.launchIntent(packageName);
        if (intent == null) {
            throw new IllegalStateException("no launcher activity for " + packageName);
        }
        ActivityOptions options = ActivityOptions.makeBasic();
        options.setLaunchDisplayId(targetDisplayId);
        int result = ActivityStarter.startActivity(intent, options.toBundle());
        Ln.i("startActivity " + packageName + " display=" + targetDisplayId + " result=" + result);
        if (result < 0) {
            throw new IllegalStateException("startActivity failed result=" + result + " for " + packageName);
        }
    }

    private Integer waitForPackageDisplay(String pkg, long timeoutMs) {
        long deadline = System.currentTimeMillis() + timeoutMs;
        Integer last = null;
        while (System.currentTimeMillis() < deadline) {
            last = TaskWatcher.findPackageDisplayId(pkg, displayId);
            if (last != null) {
                return last;
            }
            try {
                Thread.sleep(100);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return last;
            }
        }
        return last;
    }

    private void startWatcher() {
        watcher = new Thread(() -> {
            boolean seenOnDisplay = false;
            while (!closed) {
                try {
                    Thread.sleep(500);
                } catch (InterruptedException e) {
                    return;
                }
                if (packageName == null || packageName.isEmpty() || displayId < 0) {
                    continue;
                }
                Integer current = TaskWatcher.findPackageDisplayId(packageName, displayId);
                if (current == null) {
                    maybeRotateWithPhone();
                    continue;
                }
                if (current == displayId) {
                    seenOnDisplay = true;
                    maybeRotateWithPhone();
                    continue;
                }
                if (seenOnDisplay || current != displayId) {
                    emitTaskMoved(current);
                }
            }
        }, "sia-task-watch-" + sessionId);
        watcher.start();
    }

    private void emitTaskMoved(int toDisplayId) {
        if (taskMovedSent || closed) {
            return;
        }
        taskMovedSent = true;
        String msg = "task_moved:" + packageName + " from display " + displayId + " to " + toDisplayId;
        Ln.i(msg);
        events.send(
                Protocol.TYPE_DISPLAY_EVENT,
                0,
                sessionId,
                Messages.displayEvent(Protocol.DISPLAY_TASK_MOVED, 0, width, height, dpi, msg));
    }

    private void startKeepActive() {
        keepActive = new Thread(() -> {
            while (!closed) {
                try {
                    Thread.sleep(4000);
                } catch (InterruptedException e) {
                    return;
                }
                userActivity(displayId);
            }
        }, "sia-keep-active-" + sessionId);
        keepActive.start();
    }

    private void userActivity(int id) {
        try {
            Object power = FakeContext.get().getSystemService(Context.POWER_SERVICE);
            Method method = power.getClass().getMethod("userActivity", long.class, int.class, int.class);
            method.invoke(power, android.os.SystemClock.uptimeMillis(), 0, 0);
        } catch (Throwable ignored) {
            // keep-active is best-effort
        }
        try {
            Class<?> global = Class.forName("android.hardware.display.DisplayManagerGlobal");
            Object dmg = global.getMethod("getInstance").invoke(null);
            Method power = global.getMethod("requestDisplayPower", int.class, boolean.class);
            power.invoke(dmg, id, true);
        } catch (Throwable ignored) {
        }
    }

    private void applyImePolicy(int requested) {
        int policy = requested;
        if (policy == 255) {
            policy = Build.VERSION.SDK_INT >= 31 ? 2 : 0; // HIDE on 12+, LOCAL on 11
        }
        try {
            Class<?> sm = Class.forName("android.os.ServiceManager");
            Object binder = sm.getMethod("getService", String.class).invoke(null, Context.WINDOW_SERVICE);
            Class<?> stub = Class.forName("android.view.IWindowManager$Stub");
            Object wm = stub.getMethod("asInterface", android.os.IBinder.class).invoke(null, binder);
            if (Build.VERSION.SDK_INT >= 30) {
                try {
                    wm.getClass().getMethod("setDisplayImePolicy", int.class, int.class).invoke(wm, displayId, policy);
                    return;
                } catch (NoSuchMethodException ignored) {
                }
            }
            boolean show = policy == 0;
            wm.getClass().getMethod("setShouldShowIme", int.class, boolean.class).invoke(wm, displayId, show);
        } catch (Throwable t) {
            Ln.w("IME policy failed: " + t.getMessage());
            events.send(
                    Protocol.TYPE_DISPLAY_EVENT,
                    0,
                    sessionId,
                    Messages.displayEvent(Protocol.DISPLAY_IME_UNSUPPORTED, 0, width, height, dpi, "ime_policy_unsupported"));
        }
    }

    private void matchPhoneOrientation() {
        boolean phonePortrait = phonePortrait();
        boolean sessionPortrait = height >= width;
        if (phonePortrait != sessionPortrait) {
            int swap = width;
            width = height;
            height = swap;
        }
    }

    private boolean phonePortrait() {
        try {
            Display display = ((DisplayManager) FakeContext.get().getSystemService(Context.DISPLAY_SERVICE))
                    .getDisplay(Display.DEFAULT_DISPLAY);
            if (display == null) {
                display = ((android.view.WindowManager) FakeContext.get()
                        .getSystemService(Context.WINDOW_SERVICE)).getDefaultDisplay();
            }
            android.util.DisplayMetrics metrics = new android.util.DisplayMetrics();
            display.getRealMetrics(metrics);
            if (metrics.widthPixels > 0 && metrics.heightPixels > 0) {
                return metrics.heightPixels >= metrics.widthPixels;
            }
            int rotation = display.getRotation();
            return rotation == Surface.ROTATION_0 || rotation == Surface.ROTATION_180;
        } catch (Throwable t) {
            Ln.w("phone orientation unavailable: " + t.getMessage());
            return false;
        }
    }

    private int currentRotation() {
        try {
            Display display = ((DisplayManager) FakeContext.get().getSystemService(Context.DISPLAY_SERVICE))
                    .getDisplay(Display.DEFAULT_DISPLAY);
            return display == null ? 0 : display.getRotation();
        } catch (Throwable t) {
            return 0;
        }
    }

    private void maybeRotateWithPhone() {
        if (closed || virtualDisplay == null) {
            return;
        }
        boolean phonePortrait = phonePortrait();
        boolean sessionPortrait = height >= width;
        if (phonePortrait == sessionPortrait) {
            return;
        }
        try {
            rebuildForOrientation();
        } catch (Throwable t) {
            Ln.w("rotate session " + sessionId + " failed: " + t.getMessage());
        }
    }

    private synchronized void rebuildForOrientation() throws Exception {
        if (closed) {
            return;
        }
        int nextWidth = height;
        int nextHeight = width;
        Ln.i("session " + sessionId + " rotate to " + nextWidth + "x" + nextHeight);
        if (encoder != null) {
            encoder.stop();
            encoder = null;
        }
        width = nextWidth;
        height = nextHeight;
        int bitrate = req.videoBitrate > 0 ? req.videoBitrate : Protocol.DEFAULT_BITRATE;
        int maxFps = req.maxFps > 0 ? req.maxFps : 60;
        encoder = new VideoEncoder(req.codecPref, clientHevc, width, height, dpi, bitrate, maxFps, encoderCallback(bitrate));
        Surface surface = encoder.start();
        virtualDisplay.resize(width, height, dpi);
        virtualDisplay.setSurface(surface);
        encoder.requestKeyframe();
        events.send(
                Protocol.TYPE_DISPLAY_EVENT,
                0,
                sessionId,
                Messages.displayEvent(Protocol.DISPLAY_ROTATION, currentRotation(), width, height, dpi, "rotation"));
    }

    private VideoEncoder.Callback encoderCallback(final int bitrate) {
        return new VideoEncoder.Callback() {
            @Override
            public void onConfig(int codec, int w, int h, int d, byte[] annexB) {
                if (!closed && annexB != null && annexB.length > 0) {
                    byte[] payload = Messages.videoConfig(codec, w, h, d, currentRotation(), bitrate, annexB);
                    Ln.i("VIDEO_CONFIG payload=" + payload.length + " config=" + annexB.length);
                    events.send(
                            Protocol.TYPE_VIDEO_CONFIG,
                            Protocol.FLAG_CONFIG,
                            sessionId,
                            payload);
                }
            }

            @Override
            public void onFrame(long ptsUs, boolean keyframe, byte[] annexB) {
                if (!closed) {
                    int flags = keyframe ? Protocol.FLAG_KEYFRAME : 0;
                    events.send(Protocol.TYPE_VIDEO_FRAME, flags, sessionId, Messages.videoFrame(ptsUs, annexB));
                }
            }

            @Override
            public void onError(String message) {
                if (!closed) {
                    events.send(Protocol.TYPE_ERROR, 0, sessionId, Messages.error(Protocol.ERR_ENCODER, message));
                }
            }
        };
    }

    private static int even(int v) {
        return (v & 1) == 0 ? v : v + 1;
    }
}
