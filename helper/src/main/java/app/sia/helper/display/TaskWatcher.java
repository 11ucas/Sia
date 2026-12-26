package app.sia.helper.display;

import android.app.ActivityManager;
import android.content.ComponentName;

import app.sia.helper.FakeContext;
import app.sia.helper.Ln;

import java.lang.reflect.Field;
import java.util.List;

/** Detects when a package task leaves the session virtual display. */
public final class TaskWatcher {
    private TaskWatcher() {}

    /**
     * Returns the session display if any matching task is still there.
     * Otherwise returns another display that currently holds the package, or null.
     */
    public static Integer findPackageDisplayId(String packageName, int sessionDisplayId) {
        try {
            ActivityManager am = (ActivityManager) FakeContext.get().getSystemService(android.content.Context.ACTIVITY_SERVICE);
            @SuppressWarnings("deprecation")
            List<ActivityManager.RunningTaskInfo> tasks = am.getRunningTasks(64);
            if (tasks == null) {
                return null;
            }
            Integer other = null;
            for (ActivityManager.RunningTaskInfo task : tasks) {
                if (!belongsTo(task, packageName)) {
                    continue;
                }
                Integer displayId = displayIdOf(task);
                if (displayId == null) {
                    continue;
                }
                if (displayId == sessionDisplayId) {
                    return sessionDisplayId;
                }
                if (other == null) {
                    other = displayId;
                }
            }
            return other;
        } catch (Throwable t) {
            Ln.w("task query failed: " + t.getMessage());
            return null;
        }
    }

    private static boolean belongsTo(ActivityManager.RunningTaskInfo task, String packageName) {
        ComponentName top = task.topActivity;
        ComponentName base = task.baseActivity;
        if (top != null && packageName.equals(top.getPackageName())) {
            return true;
        }
        return base != null && packageName.equals(base.getPackageName());
    }

    private static Integer displayIdOf(ActivityManager.RunningTaskInfo task) {
        try {
            Field field = task.getClass().getField("displayId");
            return field.getInt(task);
        } catch (Throwable ignored) {
            // fall through
        }
        try {
            Field field = task.getClass().getDeclaredField("displayId");
            field.setAccessible(true);
            return field.getInt(task);
        } catch (Throwable t) {
            Ln.w("RunningTaskInfo.displayId unavailable: " + t.getMessage());
            return null;
        }
    }
}
