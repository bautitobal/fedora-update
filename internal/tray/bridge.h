#ifndef FEDORA_UPDATE_BRIDGE_H
#define FEDORA_UPDATE_BRIDGE_H
#include <gio/gio.h>

typedef struct FuTray FuTray;
FuTray *fu_tray_new(char **error);
void fu_tray_free(FuTray *tray);
void fu_tray_labels(FuTray *tray, const char *open, const char *check, const char *quit);
void fu_tray_update(FuTray *tray, const char *title, const unsigned char *icon, int size);
void fu_tray_notify(FuTray *tray, const char *body);
int fu_tray_poll(FuTray *tray);
#endif
