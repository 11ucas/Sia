package app.sia.helper;

import android.content.Context;
import android.content.ContextWrapper;
import android.os.Build;
import android.os.Process;

public final class FakeContext extends ContextWrapper {
    public static final String PACKAGE_NAME = "com.android.shell";

    private static FakeContext instance;

    public static synchronized FakeContext get() {
        if (instance == null) {
            Context system = Workarounds.getSystemContext();
            if (system == null) {
                throw new IllegalStateException("system context unavailable");
            }
            instance = new FakeContext(system);
        }
        return instance;
    }

    private FakeContext(Context base) {
        super(base);
    }

    @Override
    public String getPackageName() {
        return PACKAGE_NAME;
    }

    @Override
    public String getOpPackageName() {
        return PACKAGE_NAME;
    }

    @Override
    public Context getApplicationContext() {
        return this;
    }

    @Override
    public Context createPackageContext(String packageName, int flags) {
        return this;
    }

    @Override
    public Object getSystemService(String name) {
        Object service = super.getSystemService(name);
        if (service == null) {
            return null;
        }
        if (Context.CLIPBOARD_SERVICE.equals(name)
                || "semclipboard".equals(name)
                || Context.ACTIVITY_SERVICE.equals(name)) {
            try {
                java.lang.reflect.Field field = service.getClass().getDeclaredField("mContext");
                field.setAccessible(true);
                field.set(service, this);
            } catch (ReflectiveOperationException e) {
                throw new RuntimeException(e);
            }
        }
        return service;
    }

    public int shellUid() {
        return Process.SHELL_UID;
    }

    public boolean isAtLeastS() {
        return Build.VERSION.SDK_INT >= 31;
    }
}
