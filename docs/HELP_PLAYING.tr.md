# İstemciyle oynamak

İstemcinin bugün neler yaptığını anlatan kısa bir rehber. Buradaki bir şey
çalışmıyorsa bu, bildirmeye değer bir hatadır (**Hata ayıklama** sayfasına bak ya da sohbete
`/copy` yaz: raporun tamamı panoya kopyalanır).

## Hareket

- Bir yere gitmek için zemine **tıkla**. Tuşu basılı tutmak başka bir şey yapmaz, orijinaldeki gibi: gittiğin yeri değiştirmek için yeniden tıkla.
- **Ok tuşları**: Yukarı ok tuşuyla karakterinin baktığı yöne koşarsın. Sol ve sağ ok tuşlarıyla yönünü değiştirirsin. W, A ve S tuşları karakterini hareket ettirmez: bunlar orijinalin pet değiştirme, eylem ve beceri tuşlarıdır.
- Kamerayı döndürmek için sağ fare tuşuyla **sürükle** (hep arkanda duran Üçüncü şahıs
  görüşünde olmaz); **fare tekerleği** yaklaştırır ve uzaklaştırır.
- Bir yere mi sıkıştın? Bölgenin giriş noktasına dönmek için `/unstuck` yaz.

## Kamera

Üç görüş var (orijinalin seçenek penceresindekiler):

- **Serbest hareket**: kamera seni izler; sürükleyerek döndürürsün.
- **Üçüncü şahıs**: kamera karakterinle birlikte döner.
- **Eğik görüş**: aşağıya doğru sabit bir eğim; sola ve sağa döndürürsün.

Fare tekerleğiyle kamerayı orijinal oyundaki sınıra kadar uzaklaştırabilirsin. İstediğin kadar uzaklaşmak için
**Sınırsız kamera uzaklığı** kutusunu işaretle: Escape -> Sistem -> **Seçenek** -> **Ek ayarlar**.

**F9** sonraki görüşe geçer (serbest, üçüncü şahıs, eğik, sonra yine
serbest), orijinaldeki F9 gibi. `/cam free` ve `/cam orbit` görüşü sohbetten
değiştirir.

## Tuşlar

Bunlar orijinal oyunun kendi tuşlarıdır. Çoğunu değiştirebilirsin: Escape ->
Sistem -> **Seçenek** -> **Kısayol**.

| Tuş | Ne yapar |
|---|---|
| C | Karakter |
| I | Envanter (yanında ekipmanla) |
| S | Beceriler |
| A | Eylemler (hareketler, oturma) |
| P | Parti |
| Q | Görevler |
| U | Guild |
| M | Dünya haritası |
| T | Otomatik ilaç |
| E | Parti Arama |
| Y | Simya |
| L | Akademi |
| F | Tezgah ağı |
| H | Yardım (bu pencere) |
| Tab | Beş küre dolunca Çıldırma Modu |
| N | Otur / kalk |
| G | Yerdeki en yakın itemi alır (50 birim mesafe içinde, gerekirse yanına yürürsün) |
| **V basılı** | NPC'leri görebilmen için diğer oyuncuları, canavarları ve petleri gizler |
| **Z basılı** | Yakında yerde duran itemlerin adlarını gösterir (300 birim mesafe içinde) |
| X | Hızlı çubuğun "m" bölmesini kullanır (orta fare tuşu gibi) |
| R | Son fısıltıyı yanıtlar (sohbet satırını oyunun kendi fısıltı satırı olan `$<name> ` ile açar) |
| 1 ... 9, 0 | Hızlı çubuğun geçerli sayfasındaki bölmeleri kullanır |
| F1 ... F4 | Hızlı çubuğun 1-4. sayfaları |
| Boşluk + 1 ... 0 | Ek hızlı bölme çubuğundaki 41-50 numaralı bölmeleri kullanır |
| Alt + 1 ... 0 | Ek çubuğun geçerli sayfasındaki bölmeleri kullanır (bu istemciye özel; **Ek hızlı çubuklar** bölümüne bak) |
| F9 | Sonraki kamera görüşü |
| F10 | Item Mall |
| Shift + F10 | Arayüzü gizler ya da gösterir |
| Print Screen | Ekran görüntüsü kaydeder: `/log` komutunun açtığı `logs` klasörünün yanındaki `screenshots` klasörüne bir `.jpg` (sohbet satırı tam yolu söyler) |
| Enter | Sohbet satırını açar |
| Escape | En üstteki pencereyi kapatır ya da Sistem menüsünü açar (Seçenek, Yardım, Yeniden başlat, Çıkış) |
| Ins | Petinin penceresi |
| Home | Bineğine binersin ya da bineğinden inersin |
| Page Up | Petini geri gönderir |
| Del / End | Petin seni izler / hedefine saldırır |
| Page Down | Saldırı petin kendi başına ya da yalnızca söylenince savaşır |
| W | Sonraki petine ya da bineğine geçer |
| Ctrl+1 / Ctrl+2 ... 8 | Kendini / bir parti üyesini seçer |

Bir itemin adı, fare üzerindeyken ya da **Z** basılıyken görünür; diğer
zamanlarda gizlidir, orijinaldeki gibi.

Sohbet satırı (ya da başka bir metin alanı) açıkken harf ve rakam
tuşları oraya yazar; F tuşları ve Print Screen çalışmaya devam eder.

Orijinaldeki gibi Ctrl, Shift ve Alt bir tuşu değiştirmez: Ctrl+S, S gibi
Beceriler penceresini açar. İstisnalar: Ctrl+1-8 (seçme), Shift+F10 (arayüzü
gizler; geri getirmek için yeniden bas) ve Alt+1-0 (bu istemciye özel ek hızlı
çubuk); Alt+Tab, Alt+F4 ve Alt+Boşluk sistemine
bırakılır.

Konuşmak, alışveriş yapmak ya da depoyu kullanmak için bir NPC'ye tıkla. NPC ya da ışınlanma kapısı çok
uzaksa önce ona yürürsün, orijinaldeki gibi: halka gittiğin yeri gösterir ve
varınca konuşma penceresi açılır. **Bir canavarı seçmek için bir kez,
ona saldırmak için bir kez daha tıkla** (çift tıklama ya da Ctrl+tıklama
hemen saldırır). Orijinaldeki gibi karakterin menzile girer ve canavar ölene kadar
silahının hızında vurmayı sürdürür; canavar menzilden çıkarsa yeniden
yaklaşır. Uzaklaşmak saldırıyı durdurur. Yakın dövüş becerisi, animasyonu bitince normal
saldırılara döner; asa, değnek ve arp atışları
dönmez.

## Beceriler ve hızlı çubuk

**Beceriler** penceresini aç (S). Öğrenebileceğin bir becerinin simgesinin altında **+** vardır; beceriyi öğrenmek için belirtilen miktarda SP'ye ve belirtilen uzmanlık seviyesine sahip olmalısın. Orijinaldeki
gibi bazı beceriler önce başka bir beceri ister (simgenin üzerine geldiğinde hangi becerinin hangi seviyede gerektiğini görebilirsin) ve her seviye bir öncekini gerektirir.

**Öğrendiğin bir beceriyi almak için ona, sonra alt çubuktaki bir bölmeye tıkla**;
beceri oraya konur. Orijinaldeki gibi simge iki tıklama arasında imlece
yapışır. Penceredeki bir beceriye sağ tıklamak onu kullanır. Rakam tuşları
**1..9 ve 0** geçerli sayfanın on bölmesini kullanır, bölmeye **sağ tıklama** da
öyle; sol tıklama bölmedeki simgeyi alır (ikisini değiştirmek için başka bir
bölmeye, çubuktan çıkarmak için çubuğun dışında bir yere tıkla). Bölmelerin yanındaki oklarla dört sayfa arasında geçiş yapabilirsin. İmleçte bir simge varken de sayfa değiştirip simgeyi başka bir sayfaya yerleştirebilirsin. Bir beceri **hedef** ister: önce bir canavara tıkla, sonra beceriyi
kullan.

## Ek hızlı çubuklar

**Ek hızlı bölme** orijinal oyunda da vardır: on bölmelik bir çubuk daha,
her zaman ekranda (başta sağda, mini haritanın altında). Bölmeleri 41'den 50'ye kadar numaralandırılmıştır; **Boşluk + 1 ... 0** ya da sağ tıklama ile kullanılır ve
alt çubuk gibi doldurulur: bir beceriye ya da iteme, sonra bir bölmeye tıkla; simgesini almak için
bölmeye tıkla. Fare bir becerinin üzerindeyken ipucu bölmenin yanında çıkar.
Başlığında dört düğme vardır:

- uzun ok çubuğu başlığına kadar katlar ve yeniden açar;
- sağ ok onu yatay, aşağı ok dikey dizer;
- dört yönlü ok **Seçenek** penceresini açar: *Saydam* (çubuğun arkasındaki
  dünyayı görürsün), *Bölme Kilitle* (tıklama artık simge almaz;
  yine de bırakabilirsin), *Araç çubuğu Kilitle* (çubuk artık
  sürüklenemez) ve *Çift Sıra* (onluk tek sıra yerine beşer bölmelik iki sıra ya da
  sütun). **Uygula** uygular ve pencereyi açık bırakır, **Onayla** uygular ve
  kapatır, kapatma düğmesi uygulamadan kapatır.

Çubuğu taşımak için başlığından sürükle.

**Ek çubuklar bu istemciye özeldir.** Orijinal çubuğun yanında
aynı türden, sayfalı bir çubuk daha vardır: altındaki (ya da sağ ucundaki) oklar
F5, F6, ... adlı sayfaları çevirir; her sayfanın kendi on bölmesi vardır.
**Alt + 1 ... 0** ilk ek çubuğun geçerli sayfasını kullanır. Seçenek penceresinde
bir satır daha vardır, **Çubuk** ve **Sayfa**: kaç ek çubuk gösterileceğini (1-4)
ve her birinde kaç sayfa olacağını (1-5) ayarla, sonra Uygula ya da Onayla. Bütün
çubukların seçenekleri ve bırakıldıkları yer oturumlar arasında
hatırlanır, `settings.cfg` dosyasının `[ext_quick_slot]` bölümünde
(orijinal oyun kapanınca yeri unutur). Bölmelerdekiler
hızlı çubuğunun geri kalanıyla birlikte, her karakter için saklanır.

## Item taşımak

Her simge orijinaldeki gibi taşınır: **bir kez tıkla, imlece yapışsın; sonra
gideceği yere tıkla**. Sağ tıklarsan simgeyi taşımadan bırakabilirsin.

- Envanterde: bir iteme, sonra başka bir bölmeye tıkla (değiştirmek ya da yığmak için). Başka bir
  sayfaya geçmek için item imleçteyken sayfanın sekmesine, sonra bölmeye tıkla.
- Giyilen ekipman: karakterin üzerinde ona, sonra envantere tıkla. Orijinaldeki gibi, hangi
  bölmeye tıklarsan tıkla ilk boş bölmeye gider. Envanterden bir item seçip karakterine tıklarsan karakterin o itemi kuşanır. Önceki ekipmanın ise yeni itemin geldiği bölmeye taşınır.
- Dükkânda: satmak için envanterdeki bir iteme, sonra dükkân penceresine tıkla; satın almak için
  dükkândaki bir iteme, sonra envanterine tıkla.
- Depoda: koymak için envanterdeki bir iteme, sonra depoya tıkla; çıkarmak için
  depodaki bir iteme, sonra envanterine tıkla.

## Petler

Bir peti ya da bineği çağırma itemiyle çağır (envanterde sağ tıkla). **Büyüme
Pet** yanında savaşır ve kendi yiyeceğini ister; **toplayıcı pet** düşenleri
toplar. Petin penceresi (Ins) durumunu, envanterini ve ayarlarını gösterir. Eylem
penceresinde (A) **Büyüleme aksiyonu** şu anki petine bir numara yaptırır (W petlerin
arasında geçiş yapar).

## Sohbet ve komutlar

Sohbet satırı mesajları ve eğik çizgili komutları alır. `/help` bu yardımı açar ve
komutları sıralar. Test komutlarının tam listesi **Hata ayıklama** sayfasındadır (İngilizce).

Satırın ilk karakteri onu kimin duyacağını belirler, orijinal oyundaki gibi:

| Yazdığın | Kime gider |
|---|---|
| `selam` | yakınındaki herkese |
| `$Name selam` | Name adlı oyuncuya fısıltı (`/w Name selam` da olur); **R** `$<son fısıldayan> ` yazar |
| `#selam` | partine |
| `@selam` | guildine |
| `%selam` | birliğine |
| `&selam` | akademine |

Sohbetten kopyalamak için sol tuşu basılı tutup metnin üzerinde sürükle, sonra **Ctrl+C**'ye bas ya da
işaretli metne sağ tıkla. İşaretsiz metne sağ tıklamak mesajın tamamını kopyalar. Sohbet satırında da aynı
şekilde işaretleyebilir, kopyalayabilir, kesebilir ve yapıştırabilirsin (**Ctrl+C**, **Ctrl+X**, **Ctrl+V**).
Çift tıklama bir kelimeyi işaretler. Sistem mesajları ve takas penceresindeki metin de aynı
şekilde kopyalanır.

Orijinalin sohbet komutları da çalışır:

| Yazdığın | Ne yapar |
|---|---|
| `/party Name`, `/trade Name` | yakındaki bir oyuncuyu partine davet eder ya da ona ticaret önerir |
| `/kick Name`, `/leave` | bir üyeyi partinden çıkarır; partiden ayrılır |
| `/friend Name`, `/join Name` | bir oyuncuya arkadaşlık önerir ya da onu guildine davet eder |
| `/ban Name`, `/unban Name` | bir oyuncunun sohbetini gizler, yeniden gösterir |
| `/mute Name`, `/unmute Name` | bir oyuncunun fısıltılarını reddeder, yeniden kabul eder |
| `/stall` | tezgâhını açar |
| `/r` | son fısıltıyı yanıtlar |
| `/Return`, `/Reverse Return`, `/Resurrection` | aktif Premium paketindeki ilgili parşömeni kullanır |
| `/attack`, `/follow`, `/charm` | petin hedefine saldırır, seni izler, bir numara yapar |
| `/offensive`, `/defensive` | petin kendi başına ya da yalnızca söylenince savaşır |
| `/board`, `/dismount`, `/unsummon` | bineğine biner ya da ondan iner; petini geri gönderir |

Oyunun Türkçe komutları da çalışır, örneğin `/parti Name`, `/ticaret Name`
ve `/arkadaş Name`.

Yakınındakilerin söyledikleri on saniye boyunca başlarının üzerinde de durur.

Sohbet penceresinin üstündeki sekmeler (Hepsi, #Parti, @Guild, %Birlik ve
&Akademi) gördüklerini süzer: Hepsi her şeyi, bir grubun sekmesi o
grubun satırlarını, fısıltıları ve duyuruları gösterir. Sekme seçmek, boş bir sohbet
satırına o grubun işaretini de koyar. Oklarla, kaydırma düğmesiyle ya da fare
tekerleğiyle geriye git.

**Fısıltılar**: bir oyuncuya yazmak için sohbetteki bir satıra ya da fısıltı listesindeki bir ada tıkla (sohbetin
üzerindeki ilk düğme). Sohbet satırının solundaki düğme
sohbet komutlarını sıralar ve seçili oyuncunun adını yazar.

Sistem mesajları penceresindeki süzgeç düğmesi hangi mesajların gösterileceğini seçer.

**Genel mesajlar** bütün oyunculara gider: envanterindeki bir *Global chatting* itemine sağ
tıkla, mesajı "Küresel Sohbet" penceresine yaz ve **Gönder** düğmesine (ya da
Enter'a) bas. Her mesaj bir item harcar.

**Enter** sohbet satırını açar (yalnız Enter; Shift, Ctrl ya da Alt basılıyken değil)
ve yazdığını aynen yazdığın gibi gönderir. Mesajı gönderdikten sonra sohbet satırı etkin kalır, böylece sonrakini yazabilirsin. **Boş satırda Enter** ya da
**Escape** onu kapatır (çubuğun menüsü açıkken ilk Escape satırı,
sonraki menüyü kapatır). Dünyaya, bir pencereye ya da alt
çubuğa sol tıklamak da kapatır, sohbetin üzerine çizilen bir pencere de buna dahildir; sohbet penceresinin
kendisine ya da satırın alt çubukla örtüşen kısmına tıklamak onu açık
bırakır. Satır açıkken harf ve rakam tuşları pencere açmak ya da beceri kullanmak
yerine oraya yazar.

## Ses

Ses açıktır. Her şehir ve bölge kendi müziğini `Music.pk2` dosyandan, kendi
rüzgârını, kuşlarını ve diğer ortam seslerini `Data.pk2` dosyasından çalar; giriş, karakter
seçme ve karakter oluşturma ekranları açılış müziğini çalar. Bölge değişince
eski müzik yaklaşık iki buçuk saniyede kısılır ve yenisi
başlar; aynı parçayı paylaşan bölgelerde müzik sürer. Yükleme ekranı sessizdir.

Arayüz orijinalin seslerini, yalnızca orijinalin çıkardığı yerlerde çıkarır:
karakter, envanter, beceri, eylem, parti ya da akademi penceresi tuşuyla
açılıp kapanırken bir hışırtı (tuşla birinden ötekine geçerken de); aynısı
dünya haritası (M), Parti Arama (E), Otomatik ilaç (T), simya penceresi
(Y), Sistem menüsü (Escape), NPC'den açılan dükkân ya da depo ve
pencerelerin kapatma düğmesi için de geçerlidir. Görev (Q) ve guild (U) pencereleri, NPC konuşmasının
açılması ve sıradan düğmeler sessizdir, orijinaldeki gibi. Ayrıca
seviye atlamayı, iksir içmeyi, item taşımayı ya da giymeyi (türüne göre: kılıç, cüppe,
yüzük...), altın ve iksir düşmesini, onarımı ve giriş reddedilince hata sesini
duyarsın. Ayak sesleri ve savaş sesleri de vardır.

**Seçenekler:** Escape -> Sistem -> **Seçenek** orijinalin seçenek penceresini açar.
Pencere Görüntü sekmesinde açılır; üç kaydırıcı için **Ses** sekmesine tıkla: müzik,
efekt ve çevre, 0-100, her birinin yanında sesi kapatmak için bir kutu vardır. Değişiklikler
hemen duyulur. **Onayla** kaydeder ve kapatır, **Uygula** kaydeder, **Varsayılan**
üçünü de 50'ye ayarlar ve tüm kanalların sesini açar; **İptal**, kapatma düğmesi ya da
Escape kayıtlı olanı geri getirir. Başlangıç düzeyleri orijinalinkilerdir:
**müzik 30, efekt 50, çevre 50** (0, -20 dB'dir; 100 tamdır). Bunlar
`settings.cfg` dosyasının `[audio]` bölümünde tutulur (günlüğün yanında).
Ayar sekmesi adları gizler, istekleri reddeder ve durum çubuklarını gösterir. Arayüzü ölçeklemek için sohbete `/uiscale <0.5 to 3>`
(1 orijinalin boyutudur), bir adın ne kadar uzaktan görüneceği için `/names <0 to 400>`
yaz; ikisi de hatırlanır.

**Gece ve gölgeler (bu istemciye özel Görüntü ayarları):** **Gece karanlığı**
gecenin ne kadar karanlık olacağını belirler: *Orijinal* (varsayılan) onu bölgenin kendi
ışığının belirlediği gibi çizer (birçok bölgede neredeyse gündüz kadar aydınlık); *Loş* ve
*Karanlık* gün batımından sonra dünyanın ışığını kısar. **Gölgeler güneşi izler**
(başta açık) gölgeleri gün boyunca güneşle döndürür: şafakta ve akşam
uzun, öğlen kısa, gece ay ışığında soluk; **Gölge Detayı** *Detay* iken
görünür. Kapalıyken orijinalin tek sabit gölge yönü kalır. `pk2` klasöründe `Music.pk2` yoksa
dünya sessizdir ve günlük bunu söyler.

## Bot programları (bot bridge)

OpenSRO, bir bot programının istemcinin yanında çalışıp karakterini onun üzerinden oynamasına izin verir. Sen
açmadıkça kapalıdır.

- **Açmak için:** Escape -> Sistem -> **Seçenek** -> **Ek ayarlar** -> **Bot programına izin
  ver (bot bridge)** kutusunu işaretle -> Uygula ya da Onayla. Kapatmak için işareti kaldır;
  bağlı bir program varsa bağlantısı hemen kesilir.
- **Ne yapar:** istemci yalnızca bu bilgisayarda (`127.0.0.1`, port 15795) tek bir bot
  programını dinler. Program, istemcinin kullanıcı klasörüne yazdığı bir anahtar dosyasını okumalıdır
  (`bot_bridge.token`); böylece bir web sayfası ya da başka bir bilgisayar onu kullanamaz. O dosyayı kimseye
  verme; silersen istemci yenisini yazar.
- **Sunucuya söylenir.** Bir program bağlanınca istemci sunucuya bu karakteri bir botun oynadığını
  söyler. Sunucu yöneticisi botlara izin vermiyorsa sunucu bağlantı isteğini reddeder.
- **Sen görürsün.** Bir program bağlıyken ekranda **Bot bağlı** yazısı durur. Aynı anda
  elle oynamayı sürdürebilirsin.
- Port, kullanıcı klasöründeki `settings.cfg` içinde değiştirilebilir (`[bot]`, `bridge_port`). Bot
  programı yazanlar için: `docs/protocol/bot_bridge.md` (İngilizce).

## Raporlar ve geliştirici paneli

- Sohbette **`/copy`** panona tam bir rapor koyar: sürüm, konum,
  varlıklar, yükleme ve performans.
- **Oturumu kapatmak** Sistem menüsündeki **Yeniden başlat** ile olur (Escape), orijinaldeki gibi.
- **Shift+F3**: hata ayıklama paneli (sürüm, konum, varlıklar, yükleme,
  performans, bölge yolculuğu), yalnızca geliştirici sürümünde: kaynak koddan çalıştırılınca ya da
  `OPENSRO_DEV=1` ile veya `settings.cfg` içinde `[dev]` altında
  `tools=true` ile başlatılınca. Oyuncu sürümünde Shift+F3, F3'tür. (Shift+F1'in
  bölge kutusu ile oturum kapatma düğmesi ve Shift+F2'nin hata ayıklama sekmeleri ilk prototipe aitti;
  yerlerini orijinalin pencereleri aldı.)

Oturum günlüğün `user://logs/opensro.log` dosyasına kaydedilir; tam olarak nerede olduğunu görmek ya da
klasörü masaüstünde açmak için `/log` yaz.
