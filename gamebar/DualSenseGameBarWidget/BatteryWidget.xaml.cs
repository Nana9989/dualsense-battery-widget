using System;
using System.IO;
using System.Net.Http;
using System.Runtime.Serialization;
using System.Runtime.Serialization.Json;
using System.Text;
using System.Threading.Tasks;
using Microsoft.Gaming.XboxGameBar;
using Windows.UI;
using Windows.UI.Core;
using Windows.UI.Xaml;
using Windows.UI.Xaml.Controls;
using Windows.UI.Xaml.Media;
using Windows.UI.Xaml.Navigation;

namespace DualSenseGameBarWidget
{
    [DataContract]
    internal sealed class ChargingDto
    {
        [DataMember(Name = "active")]
        public bool Active { get; set; }

        [DataMember(Name = "measured")]
        public bool Measured { get; set; }

        [DataMember(Name = "watts_text")]
        public string WattsText { get; set; }

        [DataMember(Name = "rate_text")]
        public string RateText { get; set; }

        [DataMember(Name = "eta_text")]
        public string EtaText { get; set; }
    }

    [DataContract]
    internal sealed class StatusDto
    {
        [DataMember(Name = "connected")]
        public bool Connected { get; set; }

        [DataMember(Name = "product_name")]
        public string ProductName { get; set; }

        [DataMember(Name = "board_revision")]
        public string BoardRevision { get; set; }

        [DataMember(Name = "transport")]
        public string Transport { get; set; }

        [DataMember(Name = "battery_percent")]
        public int BatteryPercent { get; set; }

        [DataMember(Name = "charge_state")]
        public string ChargeState { get; set; }

        [DataMember(Name = "charge_error")]
        public bool ChargeError { get; set; }

        [DataMember(Name = "charging")]
        public ChargingDto Charging { get; set; }
    }

    public sealed partial class BatteryWidget : Page
    {
        private const string TelemetryEndpoint = "http://127.0.0.1:47391/status";

        private static readonly HttpClient SharedHttp = new HttpClient
        {
            Timeout = TimeSpan.FromMilliseconds(1200)
        };

        private static readonly DataContractJsonSerializer StatusSerializer =
            new DataContractJsonSerializer(typeof(StatusDto));

        private XboxGameBarWidget _widget;
        private DispatcherTimer _pollTimer;
        private bool _pollInFlight;

        public BatteryWidget()
        {
            InitializeComponent();
            Loaded += BatteryWidget_Loaded;
            Unloaded += BatteryWidget_Unloaded;
        }

        protected override void OnNavigatedTo(NavigationEventArgs e)
        {
            base.OnNavigatedTo(e);
            _widget = e.Parameter as XboxGameBarWidget;
            if (_widget != null)
            {
                _widget.RequestedOpacityChanged += Widget_RequestedOpacityChanged;
                ApplyWidgetOpacity(_widget.RequestedOpacity);
            }
        }

        private async void BatteryWidget_Loaded(object sender, RoutedEventArgs e)
        {
            if (_pollTimer == null)
            {
                _pollTimer = new DispatcherTimer
                {
                    Interval = TimeSpan.FromSeconds(2)
                };
                _pollTimer.Tick += PollTimer_Tick;
            }
            _pollTimer.Start();
            await RefreshTelemetryAsync();
        }

        private void BatteryWidget_Unloaded(object sender, RoutedEventArgs e)
        {
            if (_pollTimer != null)
            {
                _pollTimer.Stop();
                _pollTimer.Tick -= PollTimer_Tick;
                _pollTimer = null;
            }
            if (_widget != null)
            {
                _widget.RequestedOpacityChanged -= Widget_RequestedOpacityChanged;
                _widget = null;
            }
        }

        private async void Widget_RequestedOpacityChanged(XboxGameBarWidget sender, object args)
        {
            await Dispatcher.RunAsync(CoreDispatcherPriority.Normal, () =>
            {
                ApplyWidgetOpacity(sender.RequestedOpacity);
            });
        }

        private void ApplyWidgetOpacity(double requestedOpacity)
        {
            // Xbox Game Bar reports RequestedOpacity on a 0..100 scale (or 0..1 on some builds).
            double normalized = requestedOpacity > 1.0 ? requestedOpacity / 100.0 : requestedOpacity;
            if (normalized < 0.15)
            {
                normalized = 0.15;
            }
            if (normalized > 1.0)
            {
                normalized = 1.0;
            }
            ChromeBackdrop.Opacity = normalized;
        }

        private async void PollTimer_Tick(object sender, object e)
        {
            await RefreshTelemetryAsync();
        }

        private async Task RefreshTelemetryAsync()
        {
            if (_pollInFlight)
            {
                return;
            }
            _pollInFlight = true;

            try
            {
                string json = await SharedHttp.GetStringAsync(TelemetryEndpoint);
                StatusDto dto;
                using (var ms = new MemoryStream(Encoding.UTF8.GetBytes(json)))
                {
                    dto = StatusSerializer.ReadObject(ms) as StatusDto;
                }

                if (dto != null)
                {
                    RenderStatus(dto);
                }
            }
            catch
            {
                RenderHelperOffline();
            }
            finally
            {
                _pollInFlight = false;
            }
        }

        private void RenderHelperOffline()
        {
            ControllerTitleText.Text = "DualSense";
            BoardRevisionText.Text = "Helper Not Running";
            BatteryPercentText.Text = "--";
            BatteryPercentText.Foreground = BrushFromRgb(148, 163, 184);
            BatteryProgressBar.Value = 0;
            BatteryProgressBar.Foreground = BrushFromRgb(100, 116, 139);
            ChargingBoltIcon.Visibility = Visibility.Collapsed;
            TransportBadge.Visibility = Visibility.Collapsed;
            ChargingStripGrid.Visibility = Visibility.Collapsed;
            StatusDot.Fill = BrushFromRgb(100, 116, 139);
            LightbarAccent.Fill = BrushFromRgb(100, 116, 139);
            ChromeBackdrop.BorderBrush = BrushFromArgb(64, 100, 116, 139);
            StatusDetailText.Text = "Launch DualSenseBatteryWidget.exe";
        }

        private void RenderStatus(StatusDto dto)
        {
            ControllerTitleText.Text = string.IsNullOrEmpty(dto.ProductName) ? "DualSense" : dto.ProductName;

            if (!dto.Connected)
            {
                BoardRevisionText.Text = "Not Connected";
                BatteryPercentText.Text = "--";
                BatteryPercentText.Foreground = BrushFromRgb(148, 163, 184);
                BatteryProgressBar.Value = 0;
                BatteryProgressBar.Foreground = BrushFromRgb(100, 116, 139);
                ChargingBoltIcon.Visibility = Visibility.Collapsed;
                TransportBadge.Visibility = Visibility.Collapsed;
                ChargingStripGrid.Visibility = Visibility.Collapsed;
                StatusDot.Fill = BrushFromRgb(100, 116, 139);
                LightbarAccent.Fill = BrushFromRgb(100, 116, 139);
                ChromeBackdrop.BorderBrush = BrushFromArgb(72, 100, 116, 139);
                StatusDetailText.Text = "Waiting for DualSense...";
                return;
            }

            BoardRevisionText.Text = string.IsNullOrEmpty(dto.BoardRevision) ? "PS5 Controller" : dto.BoardRevision;

            bool isCharging = dto.Charging != null && dto.Charging.Active && !dto.ChargeError;
            Color accent;
            Color barColor;
            Color pctColor;

            if (dto.ChargeError)
            {
                accent = Color.FromArgb(255, 239, 68, 68);
                barColor = accent;
                pctColor = Color.FromArgb(255, 252, 165, 165);
                BatteryPercentText.Text = "ERR";
                BatteryProgressBar.Value = 0;
            }
            else if (isCharging)
            {
                accent = Color.FromArgb(255, 56, 189, 248);
                barColor = Color.FromArgb(255, 34, 200, 250);
                pctColor = Color.FromArgb(255, 240, 249, 255);
                BatteryPercentText.Text = dto.BatteryPercent + "%";
                BatteryProgressBar.Value = Math.Max(0, Math.Min(100, dto.BatteryPercent));
            }
            else if (dto.BatteryPercent >= 55)
            {
                accent = Color.FromArgb(255, 56, 152, 255);
                barColor = Color.FromArgb(255, 34, 211, 153);
                pctColor = Color.FromArgb(255, 248, 250, 252);
                BatteryPercentText.Text = dto.BatteryPercent + "%";
                BatteryProgressBar.Value = Math.Max(0, Math.Min(100, dto.BatteryPercent));
            }
            else if (dto.BatteryPercent > 20)
            {
                accent = Color.FromArgb(255, 245, 158, 11);
                barColor = Color.FromArgb(255, 251, 191, 36);
                pctColor = Color.FromArgb(255, 254, 243, 199);
                BatteryPercentText.Text = dto.BatteryPercent + "%";
                BatteryProgressBar.Value = Math.Max(0, Math.Min(100, dto.BatteryPercent));
            }
            else
            {
                accent = Color.FromArgb(255, 239, 68, 68);
                barColor = Color.FromArgb(255, 248, 113, 113);
                pctColor = Color.FromArgb(255, 254, 202, 202);
                BatteryPercentText.Text = dto.BatteryPercent + "%";
                BatteryProgressBar.Value = Math.Max(0, Math.Min(100, dto.BatteryPercent));
            }

            BatteryPercentText.Foreground = new SolidColorBrush(pctColor);
            BatteryProgressBar.Foreground = new SolidColorBrush(barColor);
            StatusDot.Fill = new SolidColorBrush(barColor);
            LightbarAccent.Fill = new SolidColorBrush(accent);
            ChromeBackdrop.BorderBrush = new SolidColorBrush(Color.FromArgb(95, accent.R, accent.G, accent.B));

            ChargingBoltIcon.Visibility = isCharging ? Visibility.Visible : Visibility.Collapsed;

            if (!string.IsNullOrEmpty(dto.Transport))
            {
                TransportText.Text = dto.Transport;
                TransportBadge.BorderBrush = new SolidColorBrush(Color.FromArgb(110, accent.R, accent.G, accent.B));
                TransportBadge.Visibility = Visibility.Visible;
            }
            else
            {
                TransportBadge.Visibility = Visibility.Collapsed;
            }

            if (isCharging)
            {
                StatusDetailText.Text = dto.Charging.Measured ? "Charging - Live" : "Charging - Est.";
                PowerValueText.Text = string.IsNullOrEmpty(dto.Charging.WattsText) ? "--" : dto.Charging.WattsText;
                RateValueText.Text = string.IsNullOrEmpty(dto.Charging.RateText) ? "--" : dto.Charging.RateText;
                EtaValueText.Text = string.IsNullOrEmpty(dto.Charging.EtaText) ? "--" : dto.Charging.EtaText;
                ChargingStripGrid.Visibility = Visibility.Visible;
            }
            else
            {
                StatusDetailText.Text = string.IsNullOrEmpty(dto.ChargeState) ? "On Battery" : dto.ChargeState;
                ChargingStripGrid.Visibility = Visibility.Collapsed;
            }
        }

        private static SolidColorBrush BrushFromRgb(byte r, byte g, byte b)
        {
            return new SolidColorBrush(Color.FromArgb(255, r, g, b));
        }

        private static SolidColorBrush BrushFromArgb(byte a, byte r, byte g, byte b)
        {
            return new SolidColorBrush(Color.FromArgb(a, r, g, b));
        }
    }
}
