package app.sia.helper;

import java.lang.reflect.Method;

public final class HiddenApi {
    private HiddenApi() {}

    public static void exemptAll() {
        try {
            Class<?> vmRuntime = Class.forName("dalvik.system.VMRuntime");
            Method getRuntime = vmRuntime.getDeclaredMethod("getRuntime");
            Object runtime = getRuntime.invoke(null);
            Method setHiddenApiExemptions = vmRuntime.getDeclaredMethod("setHiddenApiExemptions", String[].class);
            setHiddenApiExemptions.invoke(runtime, new Object[] {new String[] {"L"}});
        } catch (Throwable t) {
            Ln.w("hidden API exemptions unavailable: " + t.getMessage());
        }
    }
}
