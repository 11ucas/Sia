package app.sia.helper.apps;

import android.content.Intent;
import android.os.Bundle;
import android.os.IBinder;
import android.os.IInterface;

import app.sia.helper.FakeContext;
import app.sia.helper.Ln;

import java.lang.reflect.Method;

/** Starts an activity as shell via IActivityManager, without an Instrumentation. */
public final class ActivityStarter {
    private ActivityStarter() {}

    public static int startActivity(Intent intent, Bundle options) throws Exception {
        IInterface manager = activityManager();
        try {
            Class<?> thread = Class.forName("android.app.IApplicationThread");
            Class<?> profiler = Class.forName("android.app.ProfilerInfo");
            Method method = manager.getClass().getMethod(
                    "startActivityAsUser",
                    thread,
                    String.class,
                    Intent.class,
                    String.class,
                    IBinder.class,
                    String.class,
                    int.class,
                    int.class,
                    profiler,
                    Bundle.class,
                    int.class);
            Object result = method.invoke(
                    manager,
                    null,
                    FakeContext.PACKAGE_NAME,
                    intent,
                    null,
                    null,
                    null,
                    0,
                    0,
                    null,
                    options,
                    -2);
            return result instanceof Integer ? (Integer) result : 0;
        } catch (NoSuchMethodException e) {
            Ln.w("startActivityAsUser signature mismatch, trying startActivity");
            Method method = findStartActivity(manager.getClass());
            Object result = method.invoke(manager, buildStartActivityArgs(method, intent, options));
            return result instanceof Integer ? (Integer) result : 0;
        }
    }

    private static IInterface activityManager() throws Exception {
        try {
            Class<?> am = Class.forName("android.app.ActivityManager");
            return (IInterface) am.getMethod("getService").invoke(null);
        } catch (Throwable ignored) {
            Class<?> nativeAm = Class.forName("android.app.ActivityManagerNative");
            return (IInterface) nativeAm.getMethod("getDefault").invoke(null);
        }
    }

    private static Method findStartActivity(Class<?> cls) throws NoSuchMethodException {
        for (Method method : cls.getMethods()) {
            if ("startActivity".equals(method.getName()) || "startActivityAsUser".equals(method.getName())) {
                Class<?>[] p = method.getParameterTypes();
                if (p.length >= 3 && p[2] == Intent.class) {
                    return method;
                }
            }
        }
        throw new NoSuchMethodException("IActivityManager.startActivity");
    }

    private static Object[] buildStartActivityArgs(Method method, Intent intent, Bundle options) {
        Class<?>[] types = method.getParameterTypes();
        Object[] args = new Object[types.length];
        for (int i = 0; i < types.length; i++) {
            if (types[i] == Intent.class) {
                args[i] = intent;
            } else if (types[i] == Bundle.class) {
                args[i] = options;
            } else if (types[i] == String.class && args[i] == null && i < 3) {
                args[i] = FakeContext.PACKAGE_NAME;
            } else if (types[i] == int.class) {
                args[i] = 0;
            } else if (types[i] == boolean.class) {
                args[i] = false;
            } else {
                args[i] = null;
            }
        }
        if (types.length > 0 && types[types.length - 1] == int.class) {
            args[args.length - 1] = -2; // USER_CURRENT
        }
        return args;
    }
}
