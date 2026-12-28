#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// Сколько страница должна простоять без новых переходов, чтобы считать ее открытой, и сколько ждать, если она пустая или с
// кодом ошибки: за это время защита от роботов проверяет браузер и пускает дальше.
static const double calm = 1.5, patience = 9;
// У части сайтов загрузка не кончается никогда: страницу, которая уже видна, дольше не ждем.
static const double enough = 10;

static NSString *const facts =
	@"(() => { const n = performance.getEntriesByType('navigation')[0], imgs = [...document.images], root = document.documentElement, text = (document.body?.innerText ?? '').trim();"
	 "return { title: document.title.slice(0, 300), host: location.host.slice(0, 260), text: text.length, images: imgs.length, broken: imgs.filter(i => i.complete && !i.naturalWidth && i.currentSrc).length,"
	 "wide: Math.max(0, root.scrollWidth - innerWidth), viewport: !!document.querySelector('meta[name=viewport]'),"
	 "first: Math.round(n?.responseStart ?? 0), full: Math.round(n?.loadEventEnd ?? 0),"
	 "captcha: text.length < 2000 && !!document.querySelector('iframe[src*=captcha i], iframe[src*=\"challenges.cloudflare.com\"], [id*=captcha i], [class*=captcha i]') && [...document.querySelectorAll('iframe[src*=captcha i], iframe[src*=\"challenges.cloudflare.com\"], [id*=captcha i], [class*=captcha i]')].some(e => e.getBoundingClientRect().height > 20),"
	 "errors: window.timSeen?.errors ?? [], failed: window.timSeen?.count ?? 0 } })()";

// Живет в отдельном мире: страница его не видит и ничего в нем не поменяет.
static NSString *const watcher =
	@"window.timSeen = { errors: [], count: 0 }; addEventListener('error', (e) => { if (timSeen.count++ < 5) timSeen.errors.push(String(e.message).slice(0, 200)); });";

@interface Visit : NSObject <WKNavigationDelegate, WKUIDelegate>
@property (nonatomic) WKWebView *web;
@property (nonatomic) NSString *side;
@property (nonatomic) NSInteger code;
@property (nonatomic) WKNavigation *going;
@property (nonatomic) NSDate *start, *opened, *before;
@property (nonatomic) double limit;
@property (nonatomic) int wave;
@property (nonatomic) BOOL over;
@end

static int left = 0;

static void tell(NSDictionary *what) {
	NSData *line = [NSJSONSerialization dataWithJSONObject:what options:0 error:nil];
	if (!line) return;
	NSMutableData *out = [line mutableCopy];
	[out appendBytes:"\n" length:1];
	[NSFileHandle.fileHandleWithStandardOutput writeData:out];
}

@implementation Visit
- (NSNumber *)ms { return @((long)(-self.start.timeIntervalSinceNow * 1000)); }

- (void)open:(NSString *)address side:(NSString *)side size:(NSSize)size agent:(NSString *)agent limit:(double)limit {
	self.side = side; self.start = [NSDate date]; self.limit = limit;
	WKWebViewConfiguration *c = [WKWebViewConfiguration new];
	c.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
	c.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeAll;
	c.preferences.javaScriptCanOpenWindowsAutomatically = NO;
	[c.userContentController addUserScript:[[WKUserScript alloc] initWithSource:watcher injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES inContentWorld:WKContentWorld.defaultClientWorld]];
	self.web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, size.width, size.height) configuration:c];
	self.web.customUserAgent = agent;
	self.web.navigationDelegate = self; self.web.UIDelegate = self;
	[self.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:address] cachePolicy:NSURLRequestReloadIgnoringLocalCacheData timeoutInterval:limit]];
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, limit * NSEC_PER_SEC), dispatch_get_main_queue(), ^{ [self look:YES]; });
}

- (void)fail:(NSInteger)code {
	if (self.over) return;
	self.over = YES;
	tell(@{@"side": self.side, @"over": @YES, @"ms": self.ms, @"fail": @(code)});
	if (--left == 0) exit(0);
}

// look: страница постояла без переходов. Пустой и отказавшей дается время: ее может сменить настоящая.
- (void)look:(BOOL)late {
	if (self.over) return;
	[self.web evaluateJavaScript:facts inFrame:nil inContentWorld:WKContentWorld.defaultClientWorld completionHandler:^(id got, NSError *err) {
		if (self.over) return;
		NSDictionary *f = [got isKindOfClass:NSDictionary.class] ? got : @{};
		BOOL thin = self.code >= 400 || [f[@"text"] integerValue] < 40;
		if (!late && thin && self.opened && -self.opened.timeIntervalSinceNow < patience) { [self wait:1]; return; }
		self.over = YES;
		NSMutableDictionary *out = [f mutableCopy];
		out[@"side"] = self.side; out[@"over"] = @YES; out[@"late"] = late && !self.opened ? @YES : @NO; out[@"ms"] = self.opened ? @((long)([self.opened timeIntervalSinceDate:self.start] * 1000)) : self.ms;
		WKSnapshotConfiguration *c = [WKSnapshotConfiguration new];
		c.snapshotWidth = @(MIN(self.web.frame.size.width, 720));
		[self.web takeSnapshotWithConfiguration:c completionHandler:^(NSImage *img, NSError *bad) {
			NSData *raw = img.TIFFRepresentation;
			NSBitmapImageRep *r = raw ? [NSBitmapImageRep imageRepWithData:raw] : nil;
			NSData *jpg = [r representationUsingType:NSBitmapImageFileTypeJPEG properties:@{NSImageCompressionFactor: @0.72}];
			if (jpg) out[@"shot"] = [jpg base64EncodedStringWithOptions:0];
			tell(out);
			if (--left == 0) exit(0);
		}];
	}];
}

- (void)wait:(double)seconds {
	int mine = ++self.wave;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, seconds * NSEC_PER_SEC), dispatch_get_main_queue(), ^{ if (self.wave == mine) [self look:NO]; });
}

- (void)webView:(WKWebView *)w decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))ok {
	NSString *s = a.request.URL.scheme.lowercaseString;
	BOOL web = [s isEqual:@"https"] || [s isEqual:@"http"] || [s isEqual:@"about"] || [s isEqual:@"blob"] || [s isEqual:@"data"];
	ok(web && !a.shouldPerformDownload ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)w decidePolicyForNavigationResponse:(WKNavigationResponse *)r decisionHandler:(void (^)(WKNavigationResponsePolicy))ok {
	NSInteger code = [r.response isKindOfClass:NSHTTPURLResponse.class] ? ((NSHTTPURLResponse *)r.response).statusCode : 0;
	BOOL page = r.canShowMIMEType && code != 204 && code != 205;
	if (r.forMainFrame && code && (page || !self.before)) {
		self.code = code;
		tell(@{@"side": self.side, @"code": @(code), @"ms": self.ms});
	}
	ok(r.canShowMIMEType ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyCancel);
	if (r.forMainFrame && !r.canShowMIMEType && !self.before) [self fail:-1];
}

- (void)webView:(WKWebView *)w didStartProvisionalNavigation:(WKNavigation *)n { self.wave++; self.going = n; self.opened = nil; }
- (void)webView:(WKWebView *)w didCommitNavigation:(WKNavigation *)n {
	self.before = [NSDate date];
	int mine = self.wave;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, enough * NSEC_PER_SEC), dispatch_get_main_queue(), ^{ if (self.wave == mine) [self look:YES]; });
}
- (void)webView:(WKWebView *)w didFinishNavigation:(WKNavigation *)n { self.opened = self.before = [NSDate date]; [self wait:calm]; }
- (void)webView:(WKWebView *)w didFailNavigation:(WKNavigation *)n withError:(NSError *)e { if (e.code != NSURLErrorCancelled) { self.opened = self.before = [NSDate date]; [self wait:calm]; } }
// Переход может кончиться ничем: файлом, пустым ответом, отменой. Тогда на экране остается прежняя страница.
- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e {
	if (n != self.going) return;
	BOOL broken = e.code != NSURLErrorCancelled && ![e.domain isEqual:@"WebKitErrorDomain"];
	if (self.before && !(broken && self.code >= 400)) { self.opened = self.before; [self wait:calm]; }
	else if (broken) [self fail:e.code];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w { [self fail:-2]; }
- (void)webView:(WKWebView *)w requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)o initiatedByFrame:(WKFrameInfo *)f type:(WKMediaCaptureType)t decisionHandler:(void (^)(WKPermissionDecision))ok { ok(WKPermissionDecisionDeny); }
@end

void visit(const char *address, double limit) {
	@autoreleasepool {
		[NSApplication.sharedApplication setActivationPolicy:NSApplicationActivationPolicyProhibited];
		NSString *to = [NSString stringWithUTF8String:address];
		// Движок тот же, что у Safari на этом Mac, и версия называется его же.
		NSString *v = [NSBundle bundleWithPath:@"/Applications/Safari.app"].infoDictionary[@"CFBundleShortVersionString"] ?: @"26.0";
		v = [[[v componentsSeparatedByString:@"."] subarrayWithRange:NSMakeRange(0, MIN(2, [v componentsSeparatedByString:@"."].count))] componentsJoinedByString:@"."];
		static NSMutableArray *all;
		all = [NSMutableArray arrayWithObjects:[Visit new], [Visit new], nil];
		left = 2;
		[all[0] open:to side:@"desk" size:NSMakeSize(1280, 800) agent:[NSString stringWithFormat:@"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/%@ Safari/605.1.15", v] limit:limit];
		[all[1] open:to side:@"phone" size:NSMakeSize(393, 852) agent:[NSString stringWithFormat:@"Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/%@ Mobile/15E148 Safari/604.1", v] limit:limit];
		// Скрипт без конца не дает ни спросить страницу, ни снять ее: процесс кончается сам, даже если окна уже нет.
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (limit + 2) * NSEC_PER_SEC), dispatch_get_main_queue(), ^{ for (Visit *v in all) [v fail:-3]; });
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (limit + 4) * NSEC_PER_SEC), dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{ exit(0); });
		[NSApp run];
	}
}
