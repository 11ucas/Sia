package app.sia.helper.input;

import android.os.SystemClock;
import android.view.InputEvent;
import android.view.KeyEvent;
import android.view.MotionEvent;

import app.sia.helper.Ln;
import app.sia.helper.protocol.Io;
import app.sia.helper.protocol.Protocol;
import app.sia.helper.protocol.ProtocolException;

import java.lang.reflect.Method;

public final class InputInjector {
    private static final int INJECT_ASYNC = 0;
    private static final int INJECT_WAIT_FOR_RESULT = 1;

    private InputInjector() {}

    public static void touch(int displayId, int width, int height, byte[] payload) throws Exception {
        if (payload.length < 18) {
            throw new ProtocolException("INPUT_TOUCH too short");
        }
        int action = Io.u8(payload, 0);
        int pointerId = Io.u8(payload, 1);
        int pressure = Io.u16(payload, 8);
        int x = clamp(Io.u16(payload, 4), 0, Math.max(0, width - 1));
        int y = clamp(Io.u16(payload, 6), 0, Math.max(0, height - 1));
        int androidAction;
        switch (action) {
            case 0:
                androidAction = MotionEvent.ACTION_DOWN;
                break;
            case 1:
                androidAction = MotionEvent.ACTION_UP;
                break;
            case 2:
                androidAction = MotionEvent.ACTION_MOVE;
                break;
            case 3:
                androidAction = MotionEvent.ACTION_CANCEL;
                break;
            default:
                androidAction = MotionEvent.ACTION_MOVE;
                break;
        }
        long now = SystemClock.uptimeMillis();
        MotionEvent.PointerProperties props = new MotionEvent.PointerProperties();
        props.id = pointerId;
        props.toolType = MotionEvent.TOOL_TYPE_FINGER;
        MotionEvent.PointerCoords coords = new MotionEvent.PointerCoords();
        coords.x = x;
        coords.y = y;
        coords.pressure = pressure / 65535f;
        coords.size = 1f;
        MotionEvent event = MotionEvent.obtain(
                now,
                now,
                androidAction,
                1,
                new MotionEvent.PointerProperties[] {props},
                new MotionEvent.PointerCoords[] {coords},
                0,
                0,
                1f,
                1f,
                0,
                0,
                android.view.InputDevice.SOURCE_TOUCHSCREEN,
                0);
        try {
            setDisplayId(event, displayId);
            int mode = androidAction == MotionEvent.ACTION_MOVE ? INJECT_ASYNC : INJECT_WAIT_FOR_RESULT;
            inject(event, mode);
        } finally {
            event.recycle();
        }
    }

    public static void key(int displayId, byte[] payload) throws Exception {
        if (payload.length < 7) {
            throw new ProtocolException("INPUT_KEY too short");
        }
        int action = Io.u8(payload, 0) == 0 ? KeyEvent.ACTION_DOWN : KeyEvent.ACTION_UP;
        int keycode = Io.u16(payload, 1);
        int meta = Io.u16(payload, 3);
        int repeat = Io.u16(payload, 5);
        long now = SystemClock.uptimeMillis();
        KeyEvent event = new KeyEvent(now, now, action, keycode, repeat, meta);
        setDisplayId(event, displayId);
        inject(event, INJECT_WAIT_FOR_RESULT);
    }

    private static void setDisplayId(InputEvent event, int displayId) throws Exception {
        Method method = InputEvent.class.getMethod("setDisplayId", int.class);
        method.invoke(event, displayId);
    }

    private static void inject(InputEvent event, int mode) throws Exception {
        Class<?> imClass = Class.forName("android.hardware.input.InputManager");
        Object im;
        try {
            Method getInstance = imClass.getDeclaredMethod("getInstance");
            getInstance.setAccessible(true);
            im = getInstance.invoke(null);
        } catch (NoSuchMethodException e) {
            im = imClass.getMethod("getInstance").invoke(null);
        }
        Method inject = imClass.getMethod("injectInputEvent", InputEvent.class, int.class);
        Object ok = inject.invoke(im, event, mode);
        if (ok instanceof Boolean && !((Boolean) ok)) {
            throw new IllegalStateException("injectInputEvent returned false");
        }
    }

    private static int clamp(int v, int min, int max) {
        return Math.max(min, Math.min(max, v));
    }

    public static void logFailure(Throwable t) {
        Ln.w("inject failed: " + t.getMessage());
    }
}
