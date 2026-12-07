#include "bridge.h"
#include <string.h>

#define SNI "org.kde.StatusNotifierItem"
#define MENU "com.canonical.dbusmenu"
#define SERVICE "io.github.bautitobal.FedoraUpdate"

struct FuTray {
    GDBusConnection *bus;
    GDBusNodeInfo *item_info, *menu_info;
    guint item_id, menu_id, watch_id;
    GQueue actions;
    char *state;
    char *labels[3];
    GBytes *icon;
};

static const char *item_xml =
"<node><interface name='org.kde.StatusNotifierItem'>"
"<method name='Activate'><arg type='i' direction='in'/><arg type='i' direction='in'/></method>"
"<method name='SecondaryActivate'><arg type='i' direction='in'/><arg type='i' direction='in'/></method>"
"<method name='ContextMenu'><arg type='i' direction='in'/><arg type='i' direction='in'/></method>"
"<method name='Scroll'><arg type='i' direction='in'/><arg type='s' direction='in'/></method>"
"<property name='Category' type='s' access='read'/>"
"<property name='Id' type='s' access='read'/>"
"<property name='Title' type='s' access='read'/>"
"<property name='Status' type='s' access='read'/>"
"<property name='WindowId' type='u' access='read'/>"
"<property name='IconName' type='s' access='read'/>"
"<property name='IconPixmap' type='a(iiay)' access='read'/>"
"<property name='OverlayIconName' type='s' access='read'/>"
"<property name='OverlayIconPixmap' type='a(iiay)' access='read'/>"
"<property name='AttentionIconName' type='s' access='read'/>"
"<property name='AttentionIconPixmap' type='a(iiay)' access='read'/>"
"<property name='AttentionMovieName' type='s' access='read'/>"
"<property name='ToolTip' type='(sa(iiay)ss)' access='read'/>"
"<property name='ItemIsMenu' type='b' access='read'/>"
"<property name='Menu' type='o' access='read'/>"
"<signal name='NewIcon'/><signal name='NewToolTip'/><signal name='NewTitle'/>"
"<signal name='NewStatus'><arg type='s'/></signal>"
"</interface></node>";

static const char *menu_xml =
"<node><interface name='com.canonical.dbusmenu'>"
"<property name='Version' type='u' access='read'/>"
"<property name='TextDirection' type='s' access='read'/>"
"<property name='Status' type='s' access='read'/>"
"<property name='IconThemePath' type='as' access='read'/>"
"<method name='GetLayout'><arg type='i' direction='in'/><arg type='i' direction='in'/><arg type='as' direction='in'/><arg type='u' direction='out'/><arg type='(ia{sv}av)' direction='out'/></method>"
"<method name='GetGroupProperties'><arg type='ai' direction='in'/><arg type='as' direction='in'/><arg type='a(ia{sv})' direction='out'/></method>"
"<method name='GetProperty'><arg type='i' direction='in'/><arg type='s' direction='in'/><arg type='v' direction='out'/></method>"
"<method name='Event'><arg type='i' direction='in'/><arg type='s' direction='in'/><arg type='v' direction='in'/><arg type='u' direction='in'/></method>"
"<method name='EventGroup'><arg type='a(isvu)' direction='in'/><arg type='ai' direction='out'/></method>"
"<method name='AboutToShow'><arg type='i' direction='in'/><arg type='b' direction='out'/></method>"
"<method name='AboutToShowGroup'><arg type='ai' direction='in'/><arg type='ai' direction='out'/><arg type='ai' direction='out'/></method>"
"<signal name='LayoutUpdated'><arg type='u'/><arg type='i'/></signal>"
"<signal name='ItemsPropertiesUpdated'><arg type='a(ia{sv})'/><arg type='a(ias)'/></signal>"
"</interface></node>";

static GVariant *pixmap(FuTray *t, gboolean empty) {
    GVariantBuilder b;
    g_variant_builder_init(&b, G_VARIANT_TYPE("a(iiay)"));
    if (!empty && t->icon) {
        gsize size;
        const void *data = g_bytes_get_data(t->icon, &size);
        GVariant *bytes = g_variant_new_fixed_array(G_VARIANT_TYPE_BYTE, data, size, 1);
        g_variant_builder_add(&b, "(ii@ay)", 64, 64, bytes);
    }
    return g_variant_builder_end(&b);
}

static GVariant *property(GDBusConnection *c, const char *sender, const char *path,
                          const char *iface, const char *name, GError **err, gpointer data) {
    FuTray *t = data;
    if (!strcmp(iface, MENU)) {
        if (!strcmp(name, "Version")) return g_variant_new_uint32(3);
        if (!strcmp(name, "TextDirection")) return g_variant_new_string("ltr");
        if (!strcmp(name, "Status")) return g_variant_new_string("normal");
        if (!strcmp(name, "IconThemePath")) return g_variant_new_strv(NULL, 0);
        return NULL;
    }
    if (!strcmp(name, "Category")) return g_variant_new_string("SystemServices");
    if (!strcmp(name, "Id")) return g_variant_new_string("fedora-update");
    if (!strcmp(name, "Title")) return g_variant_new_string("fedora-update");
    if (!strcmp(name, "Status")) return g_variant_new_string("Active");
    if (!strcmp(name, "WindowId")) return g_variant_new_uint32(0);
    if (!strcmp(name, "ItemIsMenu")) return g_variant_new_boolean(FALSE);
    if (!strcmp(name, "Menu")) return g_variant_new_object_path("/MenuBar");
    if (!strcmp(name, "IconPixmap") || !strcmp(name, "AttentionIconPixmap")) return pixmap(t, FALSE);
    if (!strcmp(name, "OverlayIconPixmap")) return pixmap(t, TRUE);
    if (!strcmp(name, "ToolTip")) return g_variant_new("(s@a(iiay)ss)", "", pixmap(t, TRUE), "fedora-update", t->state);
    return g_variant_new_string("");
}

static GVariant *menu_properties(FuTray *t, int id) {
    GVariantBuilder b;
    g_variant_builder_init(&b, G_VARIANT_TYPE("a{sv}"));
    if (id == 0) g_variant_builder_add(&b, "{sv}", "children-display", g_variant_new_string("submenu"));
    if (id >= 1 && id <= 3) {
        g_variant_builder_add(&b, "{sv}", "label", g_variant_new_string(t->labels[id-1]));
        g_variant_builder_add(&b, "{sv}", "enabled", g_variant_new_boolean(TRUE));
        g_variant_builder_add(&b, "{sv}", "visible", g_variant_new_boolean(TRUE));
    }
    return g_variant_builder_end(&b);
}

static GVariant *layout(FuTray *t, int id, int depth) {
    GVariantBuilder children;
    g_variant_builder_init(&children, G_VARIANT_TYPE("av"));
    if (id == 0 && depth != 0) {
        for (int i = 1; i <= 3; i++) g_variant_builder_add(&children, "v", layout(t, i, 0));
    }
    return g_variant_new("(i@a{sv}@av)", id, menu_properties(t, id), g_variant_builder_end(&children));
}
static void enqueue(FuTray *t, int id, const char *event) {
    if (id >= 1 && id <= 3 && !strcmp(event, "clicked") && g_queue_get_length(&t->actions) < 16)
        g_queue_push_tail(&t->actions, GINT_TO_POINTER(id));
}
static void method(GDBusConnection *c, const char *sender, const char *path,
                    const char *iface, const char *name, GVariant *params,
                    GDBusMethodInvocation *inv, gpointer data) {
    FuTray *t = data;
    if (!strcmp(iface, SNI)) {
        if (!strcmp(name, "Activate")) enqueue(t, 1, "clicked");
        if (!strcmp(name, "SecondaryActivate")) enqueue(t, 2, "clicked");
        g_dbus_method_invocation_return_value(inv, NULL);
        return;
    }
    if (!strcmp(name, "GetLayout")) {
        int id, depth; GVariant *names;
        g_variant_get(params, "(ii@as)", &id, &depth, &names); g_variant_unref(names);
        g_dbus_method_invocation_return_value(inv, g_variant_new("(u@(ia{sv}av))", 1, layout(t, id, depth)));
    } else if (!strcmp(name, "GetGroupProperties")) {
        GVariant *ids, *names; GVariantIter iter; int id; GVariantBuilder b;
        g_variant_get(params, "(@ai@as)", &ids, &names);
        g_variant_builder_init(&b, G_VARIANT_TYPE("a(ia{sv})"));
        g_variant_iter_init(&iter, ids);
        while (g_variant_iter_next(&iter, "i", &id)) g_variant_builder_add(&b, "(i@a{sv})", id, menu_properties(t, id));
        g_variant_unref(ids); g_variant_unref(names);
        g_dbus_method_invocation_return_value(inv, g_variant_new("(@a(ia{sv}))", g_variant_builder_end(&b)));
    } else if (!strcmp(name, "GetProperty")) {
        int id; const char *key;
        g_variant_get(params, "(i&s)", &id, &key);
        GVariant *props = g_variant_ref_sink(menu_properties(t, id));
        GVariant *value = g_variant_lookup_value(props, key, NULL);
        if (value) { g_dbus_method_invocation_return_value(inv, g_variant_new("(v)", value)); g_variant_unref(value); }
        else g_dbus_method_invocation_return_dbus_error(inv, MENU ".Error.UnknownProperty", "Unknown property");
        g_variant_unref(props);
    } else if (!strcmp(name, "Event")) {
        int id; const char *event; GVariant *value; guint stamp;
        g_variant_get(params, "(i&svu)", &id, &event, &value, &stamp); enqueue(t, id, event); g_variant_unref(value);
        g_dbus_method_invocation_return_value(inv, NULL);
    } else if (!strcmp(name, "EventGroup")) {
        GVariant *events; GVariantIter iter; int id; const char *event; GVariant *value; guint stamp;
        g_variant_get(params, "(@a(isvu))", &events); g_variant_iter_init(&iter, events);
        while (g_variant_iter_next(&iter, "(i&svu)", &id, &event, &value, &stamp)) { enqueue(t, id, event); g_variant_unref(value); }
        g_variant_unref(events);
        g_dbus_method_invocation_return_value(inv, g_variant_new("(@ai)", g_variant_new_array(G_VARIANT_TYPE_INT32, NULL, 0)));
    } else if (!strcmp(name, "AboutToShow")) {
        g_dbus_method_invocation_return_value(inv, g_variant_new("(b)", FALSE));
    } else if (!strcmp(name, "AboutToShowGroup")) {
        g_dbus_method_invocation_return_value(inv, g_variant_new("(@ai@ai)", g_variant_new_array(G_VARIANT_TYPE_INT32, NULL, 0), g_variant_new_array(G_VARIANT_TYPE_INT32, NULL, 0)));
    } else g_dbus_method_invocation_return_dbus_error(inv, "org.freedesktop.DBus.Error.UnknownMethod", "Unknown method");
}
static const GDBusInterfaceVTable vtable = { .method_call = method, .get_property = property };

static void registered(GObject *source, GAsyncResult *result, gpointer data) {
    GError *err = NULL;
    GVariant *reply = g_dbus_connection_call_finish(G_DBUS_CONNECTION(source), result, &err);
    if (reply) g_variant_unref(reply);
    if (err) { g_warning("StatusNotifierWatcher: %s", err->message); g_error_free(err); }
}
static void watcher_appeared(GDBusConnection *c, const char *name, const char *owner, gpointer data) {
    g_dbus_connection_call(c, name, "/StatusNotifierWatcher", "org.kde.StatusNotifierWatcher",
        "RegisterStatusNotifierItem", g_variant_new("(s)", SERVICE), NULL,
        G_DBUS_CALL_FLAGS_NONE, 5000, NULL, registered, NULL);
}

FuTray *fu_tray_new(char **message) {
    GError *err = NULL;
    FuTray *t = g_new0(FuTray, 1); g_queue_init(&t->actions);
    t->state = g_strdup("fedora-update");
    for (int i = 0; i < 3; i++) t->labels[i] = g_strdup("");
    t->bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, &err);
    if (!t->bus) goto fail;
    GVariant *reply = g_dbus_connection_call_sync(t->bus, "org.freedesktop.DBus", "/org/freedesktop/DBus",
        "org.freedesktop.DBus", "RequestName", g_variant_new("(su)", SERVICE, 4),
        G_VARIANT_TYPE("(u)"), G_DBUS_CALL_FLAGS_NONE, 5000, NULL, &err);
    if (!reply) goto fail;
    guint status; g_variant_get(reply, "(u)", &status); g_variant_unref(reply);
    if (status != 1) { *message = g_strdup("fedora-update is already running"); fu_tray_free(t); return NULL; }
    t->item_info = g_dbus_node_info_new_for_xml(item_xml, &err); if (!t->item_info) goto fail;
    t->menu_info = g_dbus_node_info_new_for_xml(menu_xml, &err); if (!t->menu_info) goto fail;
    t->item_id = g_dbus_connection_register_object(t->bus, "/StatusNotifierItem", t->item_info->interfaces[0], &vtable, t, NULL, &err);
    if (!t->item_id) goto fail;
    t->menu_id = g_dbus_connection_register_object(t->bus, "/MenuBar", t->menu_info->interfaces[0], &vtable, t, NULL, &err);
    if (!t->menu_id) goto fail;
    t->watch_id = g_bus_watch_name_on_connection(t->bus, "org.kde.StatusNotifierWatcher", G_BUS_NAME_WATCHER_FLAGS_NONE, watcher_appeared, NULL, t, NULL);
    return t;
fail:
    *message = g_strdup(err ? err->message : "Cannot initialize tray");
    if (err) g_error_free(err);
    fu_tray_free(t); return NULL;
}
void fu_tray_free(FuTray *t) {
    if (!t) return;
    if (t->watch_id) g_bus_unwatch_name(t->watch_id);
    if (t->item_id) g_dbus_connection_unregister_object(t->bus, t->item_id);
    if (t->menu_id) g_dbus_connection_unregister_object(t->bus, t->menu_id);
    if (t->bus) {
        // Method replies are queued by GIO. In particular, Quit can make Go
        // return from Run and call os.Exit before the I/O worker sends the
        // Event/EventGroup reply. Drain outgoing messages before releasing
        // the connection so clients do not receive NoReply on a clean exit.
        GError *error = NULL;
        if (!g_dbus_connection_is_closed(t->bus) &&
            !g_dbus_connection_flush_sync(t->bus, NULL, &error)) {
            g_printerr("D-Bus shutdown: %s\n", error->message);
            g_error_free(error);
        }
        g_object_unref(t->bus);
    }
    if (t->item_info) g_dbus_node_info_unref(t->item_info);
    if (t->menu_info) g_dbus_node_info_unref(t->menu_info);
    if (t->icon) g_bytes_unref(t->icon);
    g_free(t->state); for (int i=0; i<3; i++) g_free(t->labels[i]);
    g_queue_clear(&t->actions); g_free(t);
}
void fu_tray_labels(FuTray *t, const char *open, const char *check, const char *quit) {
    const char *labels[] = {open, check, quit};
    for (int i=0; i<3; i++) { g_free(t->labels[i]); t->labels[i] = g_strdup(labels[i]); }
}
void fu_tray_update(FuTray *t, const char *title, const unsigned char *icon, int size) {
    g_free(t->state); t->state = g_strdup(title);
    if (t->icon) g_bytes_unref(t->icon);
    t->icon = g_bytes_new(icon, size);
    const char *signals[] = {"NewIcon", "NewToolTip", "NewTitle"};
    for (int i=0; i<3; i++) g_dbus_connection_emit_signal(t->bus, NULL, "/StatusNotifierItem", SNI, signals[i], NULL, NULL);
    GVariantBuilder changed;
    g_variant_builder_init(&changed, G_VARIANT_TYPE("a{sv}"));
    g_variant_builder_add(&changed,"{sv}","Title",g_variant_new_string("fedora-update"));
    g_variant_builder_add(&changed,"{sv}","IconPixmap",pixmap(t,FALSE));
    g_variant_builder_add(&changed,"{sv}","ToolTip",g_variant_new("(s@a(iiay)ss)","",pixmap(t,TRUE),"fedora-update",title));
    g_dbus_connection_emit_signal(t->bus,NULL,"/StatusNotifierItem","org.freedesktop.DBus.Properties","PropertiesChanged",
        g_variant_new("(s@a{sv}@as)",SNI,g_variant_builder_end(&changed),g_variant_new_strv(NULL,0)),NULL);
}
void fu_tray_notify(FuTray *t, const char *body) {
    GVariantBuilder hints; g_variant_builder_init(&hints, G_VARIANT_TYPE("a{sv}"));
    g_variant_builder_add(&hints,"{sv}","desktop-entry",g_variant_new_string("fedora-update"));
    g_dbus_connection_call(t->bus, "org.freedesktop.Notifications", "/org/freedesktop/Notifications",
        "org.freedesktop.Notifications", "Notify",
        g_variant_new("(susss@as@a{sv}i)", "fedora-update", 0, "software-update-available", "fedora-update", body,
            g_variant_new_strv(NULL,0), g_variant_builder_end(&hints), -1),
        NULL, G_DBUS_CALL_FLAGS_NONE, 3000, NULL, NULL, NULL);
}
int fu_tray_poll(FuTray *t) {
    for (int i=0; i<32 && g_main_context_pending(NULL); i++) g_main_context_iteration(NULL, FALSE);
    if (g_dbus_connection_is_closed(t->bus)) return -1;
    return GPOINTER_TO_INT(g_queue_pop_head(&t->actions));
}
