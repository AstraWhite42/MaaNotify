#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>

int localNotification(int request, const char *title, const char *body) {
    @autoreleasepool {
        // The notification center can raise an exception for unbundled executables.
        if (![NSBundle.mainBundle.bundleIdentifier isEqual:@"org.sourcepowered.maanotify"]) return 2;
        UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
        dispatch_semaphore_t done = dispatch_semaphore_create(0);
        __block int result = -1;
        void (^finish)(int) = ^(int status) {
            result = status;
            dispatch_semaphore_signal(done);
        };
        NSString *heading = [NSString stringWithUTF8String:title];
        NSString *text = [NSString stringWithUTF8String:body];
        [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
            if (settings.authorizationStatus == UNAuthorizationStatusNotDetermined) {
                if (!request) return finish(3);
                [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert
                                      completionHandler:^(BOOL allowed, NSError *error) {
                    finish(error ? -1 : (allowed ? 0 : 1));
                }];
                return;
            }
            if (settings.authorizationStatus == UNAuthorizationStatusDenied) return finish(1);
            if (!heading.length) return finish(0);
            UNMutableNotificationContent *content = [UNMutableNotificationContent new];
            content.title = heading;
            content.body = text;
            UNNotificationRequest *notification = [UNNotificationRequest
                requestWithIdentifier:NSUUID.UUID.UUIDString content:content trigger:nil];
            [center addNotificationRequest:notification withCompletionHandler:^(NSError *error) {
                finish(error ? -1 : 0);
            }];
        }];
        if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, (request ? 60 : 4) * NSEC_PER_SEC))) return -1;
        return result;
    }
}
